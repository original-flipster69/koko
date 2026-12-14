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
	kdir := kokoDir()

	cfg, err := loadConfig(config.Path(kdir), opts)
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

	cfgPath := config.Path(kdir)
	scheme, err := ui.DefaultScheme().With(cfg.Style.ColorScheme)
	if err != nil {
		return fmt.Errorf("failed to initialize UI scheme: %v", err)
	}

	if !cfg.Sandbox.SuppressElevatedWarning && isElevated() && !confirmElevated(os.Stdin, os.Stdout) {
		return fmt.Errorf("aborted: not starting with elevated privileges")
	}

	dir := filepath.Join(kdir, playsDir)
	reg, err := plays.Load(dir)
	if err != nil {
		return fmt.Errorf("failed to load plays: %v", err)
	}

	log, err := os.OpenFile(filepath.Join(kdir, logFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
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

	styleSection, err := style.Load(
		filepath.Join(kdir, style.FileName),
		filepath.Join(cfg.Sandbox.Root, config.ProjectConfigDir, style.FileName),
	)
	if err != nil {
		return err
	}

	var ig *ignore.Matcher
	if cfg.Ignore.Mode == config.Custom {
		ig = ignore.NewFromPatterns(cfg.Ignore.Files)
	} else {
		ig = ignore.LoadGitignore(cfg.Sandbox.Root)
	}

	cmdPolicy, err := policy.NewCommandPolicy(cfg.Sandbox.Exec.Allow, cfg.Sandbox.Exec.Deny)
	if err != nil {
		return fmt.Errorf("failed to initialize command policy: %v", err)
	}

	stack := project.Scan(cfg.Sandbox.Root)
	projCtx := stack.Summary()
	if styleSection != "" {
		if projCtx != "" {
			projCtx += "\n\n"
		}
		projCtx += styleSection
	}

	verifier := loadVerifier(sb.Root(), kdir, cfg)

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
	a := pushpuppet.New(llm, sb, os.Stdout, confirm, pushpuppet.Options{
		CmdPolicy:        cmdPolicy,
		Ignore:           ig,
		Scheme:           scheme,
		Verifier:         verifier,
		ProjectCtx:       projCtx,
		ThinkingVerbs:    cfg.Style.ThinkingVerbs,
		MaxSessionTokens: cfg.Llm.MaxSessionTokens,
		StreamTimeout:    llmStreamTimeout,
		OutboundFilters:  outFilters,
		ExecCPUSeconds:   cpuSec,
		ExecMemoryMB:     memMB,
		ExecMaxFileMB:    fileMB,
	})

	apply := func(next config.Config) (applied, restart []string) {
		return applyConfig(cfg, next, a)
	}

	cmds := make(map[string]command)
	register(cmds, commandList(sb, reg, cfg, kdir, cfgPath, sb.Root(), opts, apply)...)
	register(cmds, help{cmds})

	known := make([]string, 0, len(cmds))
	for name := range cmds {
		known = append(known, name)
	}
	for _, p := range reg.List() {
		known = append(known, ":"+p.Name)
	}

	colonHandler := func(input string, a *pushpuppet.PushPuppet) (bool, string, string) {
		parts := strings.Fields(input)
		if len(parts) == 0 {
			return true, "", ""
		}
		cur := a.Scheme()
		name := parts[0]
		if c, ok := cmds[name]; ok {
			return true, "", c.fn(cmdOpts{input: input, a: a})
		}
		playName := strings.TrimPrefix(name, ":")
		if p, ok := reg.Get(playName); ok {
			extra := strings.TrimSpace(strings.TrimPrefix(input, name))
			prompt := fmt.Sprintf("Run the '%s' play:\n\n%s", p.Name, p.Render(extra))
			return false, prompt, ""
		}
		return true, "", cur.Error(fmt.Sprintf("unknown command: %s (try :help)", name))
	}

	projNote := ""
	if p := config.ProjectConfigPath(cfg.Sandbox.Root); fileExists(p) {
		projNote = ui.Dim + scheme.Muted + "  note: project config applied from " + p + ui.Reset + "\n\n"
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
		splash += projNote
		splashes[i] = splash
	}

	return terminal.Run(a, kdir, splashes, colonHandler, known, scheme)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func applyConfig(cur *config.Config, next config.Config, a *pushpuppet.PushPuppet) (applied, restart []string) {
	d := cur.Diff(&next)

	if d.Provider {
		if p, err := provider.New(&next.Llm); err == nil {
			a.SetProvider(p)
			cur.Llm.Provider = next.Llm.Provider
			cur.Llm.Url = next.Llm.Url
			cur.Llm.ApiKey = next.Llm.ApiKey
			cur.Llm.Model = next.Llm.Model
			applied = append(applied, "provider")
		}
	} else if d.Model {
		a.SetModel(next.Llm.Model)
		cur.Llm.Model = next.Llm.Model
		applied = append(applied, "model")
	}
	if d.Verbs {
		a.SetThinkingVerbs(next.Style.ThinkingVerbs)
		cur.Style.ThinkingVerbs = next.Style.ThinkingVerbs
		applied = append(applied, "thinking verbs")
	}
	if d.MaxTokens {
		a.SetMaxSessionTokens(next.Llm.MaxSessionTokens)
		cur.Llm.MaxSessionTokens = next.Llm.MaxSessionTokens
		applied = append(applied, "max session tokens")
	}
	if d.ScrubPII {
		var filters []pushpuppet.OutboundFilter
		if next.Sandbox.ScrubPII {
			filters = append(filters, pushpuppet.ScrubPIIFilter)
		}
		a.SetOutboundFilters(filters)
		cur.Sandbox.ScrubPII = next.Sandbox.ScrubPII
		applied = append(applied, "scrub_pii")
	}
	if d.SuppressPrivacyWarning {
		applied = append(applied, "suppress privacy warning")
	}
	if d.ExecLimits {
		cpuSec, memMB, fileMB := next.Sandbox.Exec.Limits()
		a.SetExecLimits(cpuSec, memMB, fileMB)
		cur.Sandbox.Exec.Profile = next.Sandbox.Exec.Profile
		applied = append(applied, "exec profile")
	}
	if d.CmdPolicy {
		if p, err := policy.NewCommandPolicy(next.Sandbox.Exec.Allow, next.Sandbox.Exec.Deny); err == nil {
			a.SetCmdPolicy(p)
			cur.Sandbox.Exec.Allow = next.Sandbox.Exec.Allow
			cur.Sandbox.Exec.Deny = next.Sandbox.Exec.Deny
			applied = append(applied, "command policy")
		}
	}
	if d.Ignore {
		var m *ignore.Matcher
		if next.Ignore.Mode == config.Custom {
			m = ignore.NewFromPatterns(next.Ignore.Files)
		} else {
			m = ignore.LoadGitignore(next.Sandbox.Root)
		}
		a.SetIgnore(m)
		cur.Ignore = next.Ignore
		applied = append(applied, "ignore")
	}
	if d.ColorScheme {
		if s, err := ui.DefaultScheme().With(next.Style.ColorScheme); err == nil {
			a.SetScheme(s)
			cur.Style.ColorScheme = next.Style.ColorScheme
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
func commandList(sb *sandbox.Sandbox, reg *plays.Registry, cfg *config.Config, kdir, cfgPath, sbRoot string, flags Flags, apply func(config.Config) (applied, restart []string)) []cmdDef {
	return []cmdDef{
		koko{}, clear{}, undo{}, tokens{}, compact{}, plan{}, vision{},
		run{sb},
		playsCmd{reg},
		model{}, effort{}, configCmd{cfg, kdir}, save{kdir}, resume{kdir},
		reload{cfgPath, flags, apply}, cageCmd{kdir, sbRoot},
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
	if _, err := cfg.ApplyProjectConfig(root); err != nil {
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

func loadVerifier(projRoot, kdir string, cfg *config.Config) pushpuppet.Verifier {
	plPath := filepath.Join(projRoot, config.ProjectConfigDir, "pipeline.toml")
	pl, err := verify.Load(plPath)
	plSrc := filepath.Join(config.ProjectConfigDir, "pipeline.toml")
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "warning: ignoring %s: %v\n", plPath, err)
		}
		lang := config.DetectLanguage(projRoot)
		pl, err = loadLangPipeline(projRoot, cfg, kdir)
		plSrc = fmt.Sprintf("language default (%s) from ~/.koko/pipelines/%s.toml", lang, lang)
		if err != nil {
			if !os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "warning: ignoring language pipeline: %v\n", err)
			}
			return nil
		}
	}

	trust := verify.NewTrustStore(kdir)
	approved, err := trust.Approved(projRoot, pl.Hash)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: cannot read verification trust store: %v\n", err)
		return nil
	}
	if !approved {
		if !confirmPipeline(os.Stdin, os.Stdout, pl.Commands(), plSrc) {
			return nil
		}
		if err := trust.Approve(projRoot, pl.Hash); err != nil {
			fmt.Fprintf(os.Stderr, "warning: cannot record pipeline approval: %v\n", err)
			return nil
		}
	}

	return verify.NewTrigger(verify.NewRunner(projRoot, 0), pl)
}

func loadLangPipeline(projRoot string, cfg *config.Config, kdir string) (verify.Pipeline, error) {
	lang := config.DetectLanguage(projRoot)
	if lang == "" {
		return verify.Pipeline{}, os.ErrNotExist
	}

	dir := filepath.Join(kdir, "pipelines")
	plPath := filepath.Join(dir, lang+".toml")

	return verify.Load(plPath)
}

func confirmPipeline(r io.Reader, w io.Writer, cmds []string, plSrc string) bool {
	fmt.Fprintf(w, "\nThis project defines a verification pipeline (%s).\n", plSrc)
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
