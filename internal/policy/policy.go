package policy

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

type CmdPolicy struct {
	Allowlist     []string
	DenyPatterns  []string
	denyCompiled  []*regexp.Regexp
	allowedParsed map[string]bool
	requireAllow  bool
}

var DefaultDenyPatterns = []string{
	`\bsudo\b`,
	`\bsu\s`,
	`\bssh\b`,
	`\bscp\b`,
	`\bsftp\b`,
	`\bnc\b`,
	`\bncat\b`,
	`\btelnet\b`,
	`\beval\b`,
	`\bexec\b`,
	`\bsource\b`,
	`\.\s*\/?[^ ]*\.sh\b`,
	"`[^`]+`",
	`\$\([^)]+\)`,
	`\brm\s+-rf?\s+/`,
	`\bchmod\s+\+s\b`,
	`>\s*/dev/(tcp|udp)/`,
	`curl[^|]*\|\s*(?:ba)?sh\b`,
	`wget[^|]*\|\s*(?:ba)?sh\b`,
	`curl[^|]*\|\s*python\b`,
	`wget[^|]*\|\s*python\b`,
	`\bmkfifo\b`,
	`\bdd\s+if=/dev/`,
}

func NewCmdPolicy(allowlist, deny []string) (*CmdPolicy, error) {
	if len(deny) == 0 {
		deny = DefaultDenyPatterns
	}
	compiled := make([]*regexp.Regexp, 0, len(deny))
	for _, p := range deny {
		re, err := compilePattern(p)
		if err != nil {
			return nil, fmt.Errorf("compiling deny pattern %q: %w", p, err)
		}
		compiled = append(compiled, re)
	}
	allowed := make(map[string]bool, len(allowlist))
	for _, a := range allowlist {
		allowed[path.Base(a)] = true
	}
	return &CmdPolicy{
		Allowlist:     allowlist,
		DenyPatterns:  deny,
		denyCompiled:  compiled,
		allowedParsed: allowed,
		requireAllow:  len(allowlist) > 0,
	}, nil
}

// compilePattern compiles a deny entry. Entries without regex metacharacters
// are treated as literal command names and anchored to word boundaries, so
// denying "rg" matches the rg command but not "large" or "argparse".
const regexMeta = `\^$.|?*+()[]{}'"`

func compilePattern(p string) (*regexp.Regexp, error) {
	if !strings.ContainsAny(p, regexMeta) {
		return regexp.Compile(`\b` + regexp.QuoteMeta(p) + `\b`)
	}
	return regexp.Compile(p)
}

func (p *CmdPolicy) Check(cmd string) error {
	for i, re := range p.denyCompiled {
		if re.MatchString(cmd) {
			return fmt.Errorf("command blocked by deny pattern %q", p.DenyPatterns[i])
		}
	}
	if !p.requireAllow {
		return nil
	}
	first := firstToken(cmd)
	if first == "" {
		return fmt.Errorf("empty command")
	}
	if !p.allowedParsed[first] {
		return fmt.Errorf("command %q not in allowlist (allowed: %s)", first, strings.Join(p.Allowlist, ", "))
	}
	return nil
}

// firstToken extracts the command name: leading VAR=value assignments are
// skipped and an absolute path is reduced to its base name.
func firstToken(cmd string) string {
	trim := strings.TrimSpace(cmd)
	for {
		i := strings.IndexAny(trim, " \t")
		tok := trim
		if i >= 0 {
			tok = trim[:i]
		}
		if !isEnvAssignment(tok) {
			return path.Base(tok)
		}
		if i < 0 {
			return ""
		}
		trim = strings.TrimLeft(trim[i:], " \t")
	}
}

func isEnvAssignment(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	for i := 0; i < eq; i++ {
		c := tok[i]
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
