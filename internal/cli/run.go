package cli

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/original-flipster69/koko/internal/config"
	"github.com/original-flipster69/koko/internal/ignore"
	"github.com/original-flipster69/koko/internal/plays"
	"github.com/original-flipster69/koko/internal/policy"
	"github.com/original-flipster69/koko/internal/project"
	"github.com/original-flipster69/koko/internal/provider"
	"github.com/original-flipster69/koko/internal/pushpuppet"
	"github.com/original-flipster69/koko/internal/sandbox"
	"github.com/original-flipster69/koko/internal/style"
	dtools "github.com/original-flipster69/koko/internal/tools"
	"github.com/original-flipster69/koko/internal/terminal"
	"github.com/original-flipster69/koko/internal/ui"
	"github.com/original-flipster69/koko/internal/verify"
)

const (
	playsDir = "plays"
	logFile  = "koko.log"

	llmStreamTimeout = 5 * time.Minute
)

type Flags struct {
	Provider string
	Model    string
	LlmURL   string
	Sandbox  string
	Version  string
	LogLevel string
}

func Run(opts Flags) error {
	kokoRoot := kokoDir()

	cfg, err := loadConfig(config.Path(kokoRoot), opts)
	if err != nil {
		return err
	}

	llm, err := provider.New(&cfg.Llm)
	if err != nil {
		return err
	}

	sb, err := sandbox.New(cfg.Sandbox.Root, cfg.Sandbox.AllowedDirs(), cfg.Sandbox.DenyFiles, cfg.Sandbox.MaxFileSize)
	if err != nil {
		return err
	}

	cfgPath := config.Path(kokoRoot)
	scheme, err := ui.DefaultScheme().With(cfg.Style.ColorScheme)
	if err != nil {
		return fmt.Errorf("failed to initialize UI scheme: %v", err)
	}

	if !cfg.Sandbox.SuppressElevatedWarning && isElevated() && !confirmElevated(os.Stdin, os.Stdout) {
		return fmt.Errorf("aborted: not starting with elevated privileges")
	}

	playDir := filepath.Join(kokoRoot, playsDir)
	playsReg, err := plays.Load(playDir)
	if err != nil {
		return fmt.Errorf("failed to load plays: %v", err)
	}

	log, err := os.OpenFile(filepath.Join(kokoRoot, logFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		level := slog.LevelInfo
		switch strings.ToLower(opts.LogLevel) {
		case "debug":
			level = slog.LevelDebug
		case "warn":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		}
		slog.SetDefault(slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: level})))
		defer log.Close()
	}

	styleSec, err := style.Load(
		filepath.Join(kokoRoot, style.File),
		filepath.Join(cfg.Sandbox.Root, config.ProjConfDir, style.File),
	)
	if err != nil {
		return err
	}

	var ignoreMatch *ignore.Matcher
	if cfg.Ignore.Mode == config.Custom {
		ignoreMatch = ignore.NewFromPatterns(cfg.Ignore.Files)
	} else {
		ignoreMatch = ignore.LoadGitignore(cfg.Sandbox.Root)
	}

	cmdPolicy, err := policy.NewCmdPolicy(cfg.Sandbox.Exec.Allow, cfg.Sandbox.Exec.Deny)
	if err != nil {
		return fmt.Errorf("failed to initialize command policy: %v", err)
	}

	stack := project.Scan(cfg.Sandbox.Root)
	projCtx := stack.Summary()
	if styleSec != "" {
		if projCtx != "" {
			projCtx += "\n\n"
		}
		projCtx += styleSec
	}

	verifier := loadVerifier(sb.Root(), kokoRoot)

	var outFilters []pushpuppet.OutboundFilter
	if cfg.Sandbox.ScrubPII {
		outFilters = append(outFilters, pushpuppet.ScrubPIIFilter)
	}

	confirm := func(action string) bool {
		fmt.Printf("  %s%srun:%s %s%s%s  [y/N] ", ui.Bold, scheme.Secondary, ui.Reset, scheme.Label, action, ui.Reset)
		reader := bufio.NewReader(os.Stdin)
		answer, _ := reader.ReadString('\n')
		answer = strings.TrimSpace(strings.ToLower(answer))
		return answer == "y" || answer == "yes"
	}

	cpuSec, memMB, fileMB := cfg.Sandbox.Exec.Limits()
	httpTool := dtools.NewHTTP(cfg.Tools.Http, func(host string) bool {
		return confirm(fmt.Sprintf("allow http request to new host %q", host))
	})
	gitTool := dtools.NewGit(sb.Root(), cfg.Tools.Git)
	a := pushpuppet.New(llm, sb, os.Stdout, confirm, pushpuppet.Options{
		CmdPolicy:        cmdPolicy,
		Ignore:           ignoreMatch,
		Scheme:           scheme,
		Verifier:         verifier,
		ProjectCtx:       projCtx,
		ThinkingVerbs:    cfg.Style.ThinkingVerbs,
		MaxSessionTokens: cfg.Llm.MaxSessTokens,
		MaxToolRounds:    cfg.Llm.MaxToolRounds,
		StreamTimeout:    llmStreamTimeout,
		OutboundFilters:  outFilters,
		ExecCPUSeconds:   cpuSec,
		ExecMemoryMB:     memMB,
		ExecMaxFileMB:    fileMB,
		ExecOptIn:        cfg.Sandbox.Exec.OptIn,
		HTTPTool:         httpTool,
		GitTool:          gitTool,
	})

	apply := func(next config.Config) (applied, restart []string) {
		return applyConfig(cfg, next, a)
	}

	cmds := make(map[string]command)
	register(cmds, commandList(sb, playsReg, cfg, kokoRoot, cfgPath, sb.Root(), opts, apply)...)
	register(cmds, help{cmds})

	knownCmds := make([]string, 0, len(cmds))
	for it := range cmds {
		knownCmds = append(knownCmds, it)
	}
	for _, p := range playsReg.List() {
		knownCmds = append(knownCmds, ":"+p.Name)
	}

	colonHandler := func(input string, pp *pushpuppet.PushPuppet) (bool, string, string) {
		parts := strings.Fields(input)
		if len(parts) == 0 {
			return true, "", ""
		}
		cur := pp.Scheme()
		name := parts[0]
		if c, ok := cmds[name]; ok {
			return true, "", c.fn(cmdOpts{input: input, a: pp})
		}
		playName := strings.TrimPrefix(name, ":")
		if p, ok := playsReg.Get(playName); ok {
			extra := strings.TrimSpace(strings.TrimPrefix(input, name))
			prompt := fmt.Sprintf("Run the '%s' play:\n\n%s", p.Name, p.Render(extra))
			return false, prompt, ""
		}
		return true, "", cur.Error(fmt.Sprintf("unknown command: %s (try :help)", name))
	}

	projConfNote := ""
	if p := config.ProjectConfigPath(cfg.Sandbox.Root); fileExists(p) {
		projConfNote = ui.Dim + scheme.Muted + "  note: project config applied from " + p + ui.Reset + "\n\n"
	}

	mascotFrames := ui.MascotFrames(scheme)
	splashes := make([]string, len(mascotFrames))
	for i, mascot := range mascotFrames {
		splash := "\n" + scheme.Splashscreen(mascot, llm.Name(), cfg.Llm.Model, cfg.Sandbox.Root, opts.Version, stack.Detected) + "\n\n"
		if llm.Name() == "ollama" {
			splash += ui.Dim + scheme.Muted + "  note: tool support depends on model (llama3.1+, mistral, command-r)" + ui.Reset + "\n\n"
		}
		if warning := ui.PrivacyWarning(llm.Name()); !cfg.Sandbox.SuppressPrivacyWarning && warning != "" {
			splash += warning + "\n\n"
		}
		splash += projConfNote
		splashes[i] = splash
	}

	return terminal.Run(a, kokoRoot, splashes, colonHandler, knownCmds, scheme)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func applyConfig(curr *config.Config, next config.Config, pp *pushpuppet.PushPuppet) (applied, restart []string) {
	d := curr.Diff(&next)

	if d.Provider {
		if p, err := provider.New(&next.Llm); err == nil {
			pp.SetProvider(p)
			curr.Llm.Provider = next.Llm.Provider
			curr.Llm.Url = next.Llm.Url
			curr.Llm.ApiKey = next.Llm.ApiKey
			curr.Llm.Model = next.Llm.Model
			applied = append(applied, "provider")
		}
	} else if d.Model {
		pp.SetModel(next.Llm.Model)
		curr.Llm.Model = next.Llm.Model
		applied = append(applied, "model")
	}
	if d.Verbs {
		pp.SetThinkingVerbs(next.Style.ThinkingVerbs)
		curr.Style.ThinkingVerbs = next.Style.ThinkingVerbs
		applied = append(applied, "thinking verbs")
	}
	if d.MaxTokens {
		pp.SetMaxSessTokens(next.Llm.MaxSessTokens)
		curr.Llm.MaxSessTokens = next.Llm.MaxSessTokens
		applied = append(applied, "max session tokens")
	}
	if d.MaxToolRounds {
		pp.SetMaxToolRounds(next.Llm.MaxToolRounds)
		curr.Llm.MaxToolRounds = next.Llm.MaxToolRounds
		applied = append(applied, "max tool rounds")
	}
	if d.ScrubPII {
		var filters []pushpuppet.OutboundFilter
		if next.Sandbox.ScrubPII {
			filters = append(filters, pushpuppet.ScrubPIIFilter)
		}
		pp.SetOutboundFilters(filters)
		curr.Sandbox.ScrubPII = next.Sandbox.ScrubPII
		applied = append(applied, "scrub_pii")
	}
	if d.SuppressPrivacyWarning {
		applied = append(applied, "suppress privacy warning")
	}
	if d.ExecLimits {
		cpuSec, memMB, fileMB := next.Sandbox.Exec.Limits()
		pp.SetExecLimits(cpuSec, memMB, fileMB)
		curr.Sandbox.Exec.Profile = next.Sandbox.Exec.Profile
		applied = append(applied, "exec profile")
	}
	if d.CmdPolicy {
		if p, err := policy.NewCmdPolicy(next.Sandbox.Exec.Allow, next.Sandbox.Exec.Deny); err == nil {
			pp.SetCmdPolicy(p)
			curr.Sandbox.Exec.Allow = next.Sandbox.Exec.Allow
			curr.Sandbox.Exec.Deny = next.Sandbox.Exec.Deny
			applied = append(applied, "command policy")
		}
	}
	if d.Tools {
		httpTool := dtools.NewHTTP(next.Tools.Http, func(host string) bool {
			return pp.ConfirmFor(fmt.Sprintf("allow http request to new host %q", host))
		})
		gitTool := dtools.NewGit(next.Sandbox.Root, next.Tools.Git)
		pp.SetHTTPTool(httpTool)
		pp.SetGitTool(gitTool)
		pp.SetExecOptIn(next.Sandbox.Exec.OptIn)
		curr.Tools = next.Tools
		applied = append(applied, "tools (http/git)")
	}
	if d.Ignore {
		var m *ignore.Matcher
		if next.Ignore.Mode == config.Custom {
			m = ignore.NewFromPatterns(next.Ignore.Files)
		} else {
			m = ignore.LoadGitignore(next.Sandbox.Root)
		}
		pp.SetIgnore(m)
		curr.Ignore = next.Ignore
		applied = append(applied, "ignore")
	}
	if d.ColorScheme {
		if s, err := ui.DefaultScheme().With(next.Style.ColorScheme); err == nil {
			pp.SetScheme(s)
			curr.Style.ColorScheme = next.Style.ColorScheme
			applied = append(applied, "color scheme")
		}
	}

	return applied, append(restart, d.RestartLabels()...)
}

func register(cmds map[string]command, list ...cmdDef) {
	for _, c := range list {
		cmds[":"+c.name()] = command{c.desc(), c.args(), c.do}
	}
}

// commandList is the single source of truth for the built-in colon commands
// (everything except :help, which is registered separately because it needs the
// finished command map). name()/desc()/args() ignore the injected deps, so it
// can be called with zero values purely to enumerate commands.
func commandList(sb *sandbox.Sandbox, plays *plays.Registry, cfg *config.Config, kokoRoot, cfgPath, sandboxRoot string, flags Flags, apply func(config.Config) (applied, restart []string)) []cmdDef {
	return []cmdDef{
		koko{}, clear{}, undo{}, tokens{}, compact{}, plan{}, vision{},
		run{sb},
		playsCmd{plays},
		model{}, effort{}, configCmd{cfg, kokoRoot}, save{kokoRoot}, resume{kokoRoot},
		reload{cfgPath, flags, apply}, cageCmd{kokoRoot, sandboxRoot},
	}
}

func kokoDir() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "koko")
	}
	return filepath.Join(os.Getenv("HOME"), ".koko")
}

func loadConfig(path string, opts Flags) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	root := opts.Sandbox
	if root == "" {
		root = cfg.Sandbox.Root
	}
	if _, err := cfg.ApplyProjConf(root); err != nil {
		return nil, err
	}
	cfg.ApplyFlags(opts.Provider, opts.Model, opts.LlmURL, opts.Sandbox)
	cfg.ApplyEnv()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func isElevated() bool {
	if runtime.GOOS == "windows" {
		return os.Geteuid() == 0
	}
	return os.Getuid() == 0
}

func confirmElevated(r io.Reader, w io.Writer) bool {
	fmt.Fprintf(w, "Running with elevated privileges. Continue? [y/N] ")
	reader := bufio.NewReader(r)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes"
}

func loadVerifier(projectRoot, kokoRoot string) pushpuppet.Verifier {
	pipelinePath := filepath.Join(projectRoot, config.ProjConfDir, "pipeline.toml")
	pipeline, err := verify.Load(pipelinePath)
	pipelineSource := filepath.Join(config.ProjConfDir, "pipeline.toml")
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "warning: ignoring %s: %v\n", pipelinePath, err)
		}
		language := config.DetectLanguage(projectRoot)
		pipeline, err = loadLangPipeline(projectRoot, kokoRoot)
		pipelineSource = fmt.Sprintf("language default (%s) from ~/.koko/pipelines/%s.toml", language, language)
		if err != nil {
			if !os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "warning: ignoring language pipeline: %v\n", err)
			}
			return nil
		}
	}

	trust := verify.NewTrustStore(kokoRoot)
	approved, err := trust.Approved(projectRoot, pipeline.Hash)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: cannot read verification trust store: %v\n", err)
		return nil
	}
	if !approved {
		if !confirmPipeline(os.Stdin, os.Stdout, pipeline.Commands(), pipelineSource) {
			return nil
		}
		if err := trust.Approve(projectRoot, pipeline.Hash); err != nil {
			fmt.Fprintf(os.Stderr, "warning: cannot record pipeline approval: %v\n", err)
			return nil
		}
	}

	return verify.NewTrigger(verify.NewRunner(projectRoot, 0), pipeline)
}

func loadLangPipeline(projectRoot string, kokoRoot string) (verify.Pipeline, error) {
	language := config.DetectLanguage(projectRoot)
	if language == "" {
		return verify.Pipeline{}, os.ErrNotExist
	}

	pipelineDir := filepath.Join(kokoRoot, "pipelines")
	pipelinePath := filepath.Join(pipelineDir, language+".toml")

	return verify.Load(pipelinePath)
}

func confirmPipeline(r io.Reader, w io.Writer, cmds []string, pipelineSource string) bool {
	fmt.Fprintf(w, "\nThis project defines a verification pipeline (%s).\n", pipelineSource)
	fmt.Fprintf(w, "After the agent edits files, koko will run these commands on your machine:\n\n")
	for _, c := range cmds {
		fmt.Fprintf(w, "  $ %s\n", c)
	}
	fmt.Fprintf(w, "\nApprove and trust this pipeline for this project? [y/N] ")
	reader := bufio.NewReader(r)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes"
}
