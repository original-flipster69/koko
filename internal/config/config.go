package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Provider string

const (
	Anthropic Provider = "anthropic"
	Mistral   Provider = "mistral"
	Ollama    Provider = "ollama"
)

type ExecProfile string

const (
	Strict     ExecProfile = "strict"
	Default    ExecProfile = "default"
	Permissive ExecProfile = "permissive"
	Off        ExecProfile = "off"
)

type IgnoreMode string

const (
	Gitignore IgnoreMode = "gitignore"
	Custom    IgnoreMode = "custom"
)

type LlmConfig struct {
	Provider      Provider `toml:"provider"`
	Model         string   `toml:"model"`
	ApiKey        string   `toml:"-"`
	Url           string   `toml:"url"`
	MaxTokens     int      `toml:"max_tokens"`
	MaxSessTokens int      `toml:"max_session_tokens"`
	MaxToolRounds int      `toml:"max_tool_rounds"`
}

type SandboxConfig struct {
	Root                    string     `toml:"root"`
	AdditionalDirs          []string   `toml:"additional_dirs"`
	DenyFiles               []string   `toml:"deny_files"`
	MaxFileSize             int64      `toml:"max_file_size"`
	ScrubPII                bool       `toml:"scrub_pii"`
	SuppressElevatedWarning bool       `toml:"suppress_elevated_warning"`
	SuppressPrivacyWarning  bool       `toml:"suppress_privacy_warning"`
	Exec                    ExecConfig `toml:"exec"`
}

type ExecConfig struct {
	Profile ExecProfile `toml:"profile"`
	Allow   []string    `toml:"allow"`
	Deny    []string    `toml:"deny"`
	// OptIn controls whether the exec_command tool is exposed to the LLM at
	// all. When false (the default) the tool is not transmitted as available
	// and every call is refused, so common workloads should use the dedicated
	// http_request / git tools instead.
	OptIn bool `toml:"opt_in"`
}

type HttpConfig struct {
	Enabled      bool     `toml:"enabled"`
	AllowedHosts []string `toml:"allowed_hosts"`
	DeniedHosts  []string `toml:"denied_hosts"`
	MaxBodyBytes int64    `toml:"max_body_bytes"`
	TimeoutSecs  int      `toml:"timeout_secs"`
}

type GitBranchConfig struct {
	Deny []string `toml:"deny"`
}

type GitConfig struct {
	Enabled         bool            `toml:"enabled"`
	AllowedPush     bool            `toml:"allowed_push"`
	AllowedPull     bool            `toml:"allowed_pull"`
	AllowedDiff     bool            `toml:"allowed_diff"`
	AllowedLog      bool            `toml:"allowed_log"`
	AllowedAutoMerge bool           `toml:"allowed_auto_merge"`
	AllowedEditConfig bool          `toml:"allowed_edit_config"`
	AllowedNewBranch bool           `toml:"allowed_new_branch"`
	AllowedSwitchBranch bool        `toml:"allowed_switch_branch"`
	Branch          GitBranchConfig `toml:"branch"`
	UserName        string          `toml:"user_name"`
	UserEmail       string          `toml:"user_email"`
}

type ToolsConfig struct {
	Http HttpConfig `toml:"http"`
	Git  GitConfig  `toml:"git"`
}

type IgnoreConfig struct {
	Mode  IgnoreMode `toml:"mode"`
	Files []string   `toml:"files"`
}

type StyleConfig struct {
	ThinkingVerbs []string       `toml:"thinking_verbs"`
	ColorScheme   map[string]int `toml:"color_scheme"`
}

type Config struct {
	Llm     LlmConfig     `toml:"llm"`
	Sandbox SandboxConfig `toml:"sandbox"`
	Ignore  IgnoreConfig  `toml:"ignore"`
	Style   StyleConfig   `toml:"style"`
	Tools   ToolsConfig   `toml:"tools"`
}

func defaultConf() *Config {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	return &Config{
		Llm: LlmConfig{
			Provider:      Mistral,
			Model:         "mistral-medium-3-5",
			Url:           "",
			MaxTokens:     16384,
			MaxSessTokens: 1_000_000,
			MaxToolRounds: 30,
		},
		Sandbox: SandboxConfig{
			Root: cwd,
			DenyFiles: []string{
				".env", ".env.*", "*.pem", "*.key", "id_rsa*",
				"credentials.json", "*.secret", "*.password",
			},
			MaxFileSize: 1024 * 1024,
			ScrubPII:    true,
			Exec: ExecConfig{
				Profile: Default,
			},
		},
		Ignore: IgnoreConfig{
			Mode: Gitignore,
		}, Style: StyleConfig{
			ThinkingVerbs: []string{
				"banana munching", "marinating", "concocting", "brewing",
			},
		},
		Tools: ToolsConfig{
			Http: HttpConfig{
				Enabled:      true,
				MaxBodyBytes: 1024 * 1024,
				TimeoutSecs:  30,
			},
			Git: GitConfig{
				Enabled:  true,
				Branch:   GitBranchConfig{Deny: []string{"main", "master"}},
			},
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := defaultConf()

	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	if _, err := toml.DecodeFile(path, cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	return cfg, nil
}

const (
	ProjConfDir = ".koko"
	ConfFile    = "config.toml"
)

func ProjectConfigPath(sandboxRoot string) string {
	return filepath.Join(sandboxRoot, ProjConfDir, ConfFile)
}

func Path(kokoDir string) string {
	return filepath.Join(kokoDir, ConfFile)
}

var languageFiles = []struct {
	file     string
	language string
}{
	{"pom.xml", "java-maven"},       // Java Maven
	{"build.gradle", "java-gradle"}, // Java Gradle / Kotlin / Groovy
	{"package.json", "nodejs"},      // Node.js
	{"requirements.txt", "python"},  // Python
	{"pyproject.toml", "python"},    // Python
	{"Cargo.toml", "rust"},          // Rust
	{"go.mod", "go"},                // Go
	{"Gemfile", "ruby"},             // Ruby
	{"composer.json", "php"},        // PHP
	{"Makefile", "c-cpp"},           // C/C++
	{".csproj", "csharp"},           // C#
}

func DetectLanguage(projectRoot string) string {
	for _, lf := range languageFiles {
		path := filepath.Join(projectRoot, lf.file)
		if _, err := os.Stat(path); err == nil {
			return lf.language
		}
	}

	return ""
}

func (c *Config) ApplyProjConf(sandboxRoot string) ([]string, error) {
	if sandboxRoot == "" {
		return nil, nil
	}
	path := ProjectConfigPath(sandboxRoot)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading project config: %w", err)
	}

	var proj Config
	md, err := toml.DecodeFile(path, &proj)
	if err != nil {
		return nil, fmt.Errorf("parsing project config: %w", err)
	}

	var applied []string
	if md.IsDefined("llm", "model") {
		c.Llm.Model = proj.Llm.Model
		applied = append(applied, "llm.model")
	}
	if md.IsDefined("llm", "max_tokens") {
		c.Llm.MaxTokens = proj.Llm.MaxTokens
		applied = append(applied, "llm.max_tokens")
	}
	if md.IsDefined("style", "thinking_verbs") {
		c.Style.ThinkingVerbs = proj.Style.ThinkingVerbs
		applied = append(applied, "style.thinking_verbs")
	}
	if md.IsDefined("style", "color_scheme") {
		c.Style.ColorScheme = proj.Style.ColorScheme
		applied = append(applied, "style.color_scheme")
	}
	return applied, nil
}

func (c *Config) ApplyFlags(provider, model, llmUrl, sandbox string) {
	if provider != "" {
		c.Llm.Provider = Provider(provider)
	}
	if model != "" {
		c.Llm.Model = model
	}
	if llmUrl != "" {
		c.Llm.Url = llmUrl
	}
	if sandbox != "" {
		c.Sandbox.Root = sandbox
	}
}

func (c *Config) ApplyEnv() {
	envName := apiKeyEnvName(c.Llm.Provider)
	if v := os.Getenv(envName); v != "" {
		c.Llm.ApiKey = v
	}
}

func (c *Config) Validate() error {
	if err := c.Llm.Validate(); err != nil {
		return err
	}
	if err := c.Sandbox.Validate(); err != nil {
		return err
	}
	if err := c.Ignore.Validate(); err != nil {
		return err
	}
	if err := c.Tools.Http.Validate(); err != nil {
		return err
	}
	if err := c.Tools.Git.Validate(); err != nil {
		return err
	}
	return nil
}

func (l *LlmConfig) Validate() error {
	switch l.Provider {
	case Anthropic, Mistral, Ollama:
	default:
		return fmt.Errorf("unknown llm.provider: %q (must be anthropic, mistral, or ollama)", l.Provider)
	}
	if (l.Provider == Anthropic || l.Provider == Mistral) && l.ApiKey == "" {
		return fmt.Errorf("%s provider requires an API key (set %s)", l.Provider, apiKeyEnvName(l.Provider))
	}
	if l.Model == "" {
		return fmt.Errorf("llm.model must not be empty")
	}
	if err := checkModelProvider(l.Provider, l.Model); err != nil {
		return err
	}
	if l.MaxTokens <= 0 {
		return fmt.Errorf("llm.max_tokens must be positive (got %d)", l.MaxTokens)
	}
	if l.MaxSessTokens < 0 {
		return fmt.Errorf("llm.max_session_tokens must be non-negative (got %d; use 0 for unlimited)", l.MaxSessTokens)
	}
	if l.MaxToolRounds <= 0 {
		return fmt.Errorf("llm.max_tool_rounds must be positive (got %d)", l.MaxToolRounds)
	}
	if l.Url != "" {
		if err := validateLlmUrl(l.Url); err != nil {
			return fmt.Errorf("llm.url: %w", err)
		}
	}
	return nil
}

func validateLlmUrl(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Host == "" {
		return fmt.Errorf("url must include a host")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return nil
		}
		return fmt.Errorf("plain http only allowed for localhost (got host %q)", host)
	default:
		return fmt.Errorf("scheme must be https or http (got %q)", u.Scheme)
	}
}

func (s *SandboxConfig) AllowedDirs() []string {
	return append([]string{s.Root}, s.AdditionalDirs...)
}

func (s *SandboxConfig) Validate() error {
	if s.Root == "" {
		return fmt.Errorf("sandbox.root must not be empty")
	}
	if !filepath.IsAbs(s.Root) {
		return fmt.Errorf("sandbox.root must be absolute (got %q)", s.Root)
	}
	for _, d := range s.AdditionalDirs {
		if !filepath.IsAbs(d) {
			return fmt.Errorf("sandbox.additional_dirs entry must be absolute (got %q)", d)
		}
	}
	if s.MaxFileSize <= 0 {
		return fmt.Errorf("sandbox.max_file_size must be positive (got %d)", s.MaxFileSize)
	}
	if err := s.Exec.Validate(); err != nil {
		return err
	}
	return nil
}

func (i *IgnoreConfig) Validate() error {
	switch i.Mode {
	case "", Gitignore, Custom:
	default:
		return fmt.Errorf("unknown ignore.mode: %q (must be gitignore or custom)", i.Mode)
	}
	return nil
}

func (e *ExecConfig) Validate() error {
	switch e.Profile {
	case "", Strict, Default, Permissive, Off:
	default:
		return fmt.Errorf("unknown sandbox.exec.profile: %q (must be strict, default, permissive, or off)", e.Profile)
	}
	return nil
}

func (h *HttpConfig) Validate() error {
	if h.MaxBodyBytes <= 0 {
		return fmt.Errorf("tools.http.max_body_bytes must be positive (got %d)", h.MaxBodyBytes)
	}
	if h.TimeoutSecs <= 0 {
		return fmt.Errorf("tools.http.timeout_secs must be positive (got %d)", h.TimeoutSecs)
	}
	for _, host := range append(append([]string{}, h.AllowedHosts...), h.DeniedHosts...) {
		if err := validateHostPattern(host); err != nil {
			return fmt.Errorf("tools.http host entry %q: %w", host, err)
		}
	}
	return nil
}

func validateHostPattern(host string) error {
	if host == "" {
		return fmt.Errorf("must not be empty")
	}
	if strings.ContainsAny(host, " \t\r\n\"'") {
		return fmt.Errorf("contains whitespace or quotes")
	}
	if strings.Contains(host, "://") || strings.ContainsAny(host, "/?#@") {
		return fmt.Errorf("must be a bare host (optionally with port and leading dot for subdomains), no scheme or path")
	}
	return nil
}

func (g *GitConfig) Validate() error {
	for _, b := range g.Branch.Deny {
		if !validBranchPattern(b) {
			return fmt.Errorf("tools.git.branch.deny entry %q is not a valid branch name or glob", b)
		}
	}
	if g.UserEmail != "" && !strings.Contains(g.UserEmail, "@") {
		return fmt.Errorf("tools.git.user_email %q does not look like an email address", g.UserEmail)
	}
	return nil
}

// validBranchPattern accepts a plain branch name or a simple glob suffix
// (e.g. "release/*").
func validBranchPattern(b string) bool {
	if b == "" {
		return false
	}
	if strings.ContainsAny(b, " \t\r\n~^:?[]\\") || strings.HasPrefix(b, "/") || strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".") || strings.Contains(b, "..") {
		return false
	}
	if strings.Contains(b, "*") {
		return strings.Count(b, "*") == 1 && strings.HasSuffix(b, "/*")
	}
	return true
}

func (e *ExecConfig) Limits() (cpuSec, memMB, fileMB int) {
	switch e.Profile {
	case Strict:
		return 30, 512, 100
	case Permissive:
		return 1800, 8192, 2000
	case Off:
		return 0, 0, 0
	default:
		return 300, 2048, 500
	}
}

func checkModelProvider(p Provider, model string) error {
	switch {
	case strings.HasPrefix(model, "Anthropic-") && p != Anthropic:
		return fmt.Errorf("model %q looks Anthropic but provider is %q", model, p)
	case (strings.HasPrefix(model, "mistral-") ||
		strings.HasPrefix(model, "codestral-") ||
		strings.HasPrefix(model, "magistral-")) && p != Mistral:
		return fmt.Errorf("model %q looks Mistral but provider is %q", model, p)
	}
	return nil
}

func apiKeyEnvName(p Provider) string {
	switch p {
	case Anthropic:
		return "CLAUDE_API_KEY"
	case Mistral:
		return "MISTRAL_API_KEY"
	}
	return ""
}

type Diff struct {
	Provider, Model, Verbs, MaxTokens, MaxToolRounds, ScrubPII, ExecLimits, CmdPolicy, Ignore, ColorScheme bool
	Tools                                                                                               bool
	sandboxRoot, sandboxDirs, denyFiles, maxFileSize, SuppressPrivacyWarning                               bool
}

// FIXME at some point clearly show old vs new value instead just 'changed'
func (c *Config) Diff(next *Config) Diff {
	providerChanged := next.Llm.Provider != c.Llm.Provider ||
		next.Llm.Url != c.Llm.Url ||
		next.Llm.ApiKey != c.Llm.ApiKey
	return Diff{
		Provider:               providerChanged,
		Model:                  !providerChanged && next.Llm.Model != c.Llm.Model,
		Verbs:                  !equalStrings(next.Style.ThinkingVerbs, c.Style.ThinkingVerbs),
		MaxTokens:              next.Llm.MaxSessTokens != c.Llm.MaxSessTokens,
		MaxToolRounds:          next.Llm.MaxToolRounds != c.Llm.MaxToolRounds,
		ScrubPII:               next.Sandbox.ScrubPII != c.Sandbox.ScrubPII,
		ExecLimits:             next.Sandbox.Exec.Profile != c.Sandbox.Exec.Profile,
		CmdPolicy:              !equalStrings(next.Sandbox.Exec.Allow, c.Sandbox.Exec.Allow) || !equalStrings(next.Sandbox.Exec.Deny, c.Sandbox.Exec.Deny),
		Ignore:                 next.Ignore.Mode != c.Ignore.Mode || !equalStrings(next.Ignore.Files, c.Ignore.Files),
		ColorScheme:            !equalIntMap(next.Style.ColorScheme, c.Style.ColorScheme),
		Tools:                  !toolsEqual(next.Tools, c.Tools),
		sandboxRoot:            next.Sandbox.Root != c.Sandbox.Root,
		sandboxDirs:            !equalStrings(next.Sandbox.AdditionalDirs, c.Sandbox.AdditionalDirs),
		denyFiles:              !equalStrings(next.Sandbox.DenyFiles, c.Sandbox.DenyFiles),
		maxFileSize:            next.Sandbox.MaxFileSize != c.Sandbox.MaxFileSize,
		SuppressPrivacyWarning: next.Sandbox.SuppressPrivacyWarning != c.Sandbox.SuppressPrivacyWarning,
	}
}

func (d Diff) RestartLabels() []string {
	var l []string
	for _, e := range []struct {
		on    bool
		label string
	}{
		{d.sandboxRoot, "sandbox root"},
		{d.sandboxDirs, "additional dirs"},
		{d.denyFiles, "deny files"},
		{d.maxFileSize, "max file size"},
	} {
		if e.on {
			l = append(l, e.label)
		}
	}
	return l
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func toolsEqual(a, b ToolsConfig) bool {
	return a.Http.Enabled == b.Http.Enabled &&
		equalStrings(a.Http.AllowedHosts, b.Http.AllowedHosts) &&
		equalStrings(a.Http.DeniedHosts, b.Http.DeniedHosts) &&
		a.Http.MaxBodyBytes == b.Http.MaxBodyBytes &&
		a.Http.TimeoutSecs == b.Http.TimeoutSecs &&
		a.Git.Enabled == b.Git.Enabled &&
		a.Git.AllowedPush == b.Git.AllowedPush &&
		a.Git.AllowedPull == b.Git.AllowedPull &&
		a.Git.AllowedDiff == b.Git.AllowedDiff &&
		a.Git.AllowedLog == b.Git.AllowedLog &&
		a.Git.AllowedAutoMerge == b.Git.AllowedAutoMerge &&
		a.Git.AllowedEditConfig == b.Git.AllowedEditConfig &&
		a.Git.AllowedNewBranch == b.Git.AllowedNewBranch &&
		a.Git.AllowedSwitchBranch == b.Git.AllowedSwitchBranch &&
		equalStrings(a.Git.Branch.Deny, b.Git.Branch.Deny) &&
		a.Git.UserName == b.Git.UserName &&
		a.Git.UserEmail == b.Git.UserEmail
}

func equalIntMap(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
