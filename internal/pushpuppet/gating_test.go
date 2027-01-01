package pushpuppet

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/original-flipster69/koko/internal/config"
	"github.com/original-flipster69/koko/internal/provider"
	"github.com/original-flipster69/koko/internal/sandbox"
	"github.com/original-flipster69/koko/internal/ui"
)

func toolNames(pp *PushPuppet) []string {
	var names []string
	for _, t := range pp.tools {
		names = append(names, t.Name)
	}
	return names
}

func hasTool(pp *PushPuppet, name string) bool {
	for _, n := range toolNames(pp) {
		if n == name {
			return true
		}
	}
	return false
}

func newGatedPuppet(t *testing.T, opts Options) *PushPuppet {
	t.Helper()
	sb, err := sandbox.New(t.TempDir(), nil, nil, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	prov := &fakeProvider{maxCallsBeforeText: 1}
	if opts.Scheme == (ui.Scheme{}) {
		opts.Scheme = ui.DefaultScheme()
	}
	pp := New(prov, sb, &bytes.Buffer{}, nil, opts)
	pp.SetSuppressSpinner(true)
	return pp
}

func TestExecCommandHiddenUnlessOptIn(t *testing.T) {
	pp := newGatedPuppet(t, Options{})
	if hasTool(pp, "exec_command") {
		t.Error("exec_command must NOT be transmitted to the LLM by default (opt-in)")
	}

	pp.SetExecOptIn(true)
	if !hasTool(pp, "exec_command") {
		t.Error("exec_command should be listed when sandbox.exec.opt_in = true")
	}
}

func TestExecCommandRefusedEvenIfCalled(t *testing.T) {
	pp := newGatedPuppet(t, Options{})
	res := pp.execCmd(context.Background(), provider.ToolCall{Name: "exec_command", Args: map[string]string{"command": "ls"}})
	if !strings.HasPrefix(res, "error:") || !strings.Contains(res, "opt_in") {
		t.Errorf("execCmd without opt-in must refuse with opt_in hint, got: %s", res)
	}
}

func TestHTTPToolGating(t *testing.T) {
	httpOn := config.ToolsConfig{Http: config.HttpConfig{Enabled: true, MaxBodyBytes: 1024, TimeoutSecs: 5}}
	pp := newGatedPuppet(t, Options{Tools: httpOn})
	if !hasTool(pp, "http_request") {
		t.Error("http_request should be listed when tools.http.enabled = true")
	}

	httpOff := config.ToolsConfig{Http: config.HttpConfig{Enabled: false, MaxBodyBytes: 1024, TimeoutSecs: 5}}
	pp2 := newGatedPuppet(t, Options{Tools: httpOff})
	if hasTool(pp2, "http_request") {
		t.Error("http_request must NOT be listed when tools.http.enabled = false")
	}

	pp3 := newGatedPuppet(t, Options{})
	if hasTool(pp3, "http_request") {
		t.Error("http_request must NOT be listed when tools.http.enabled is false (zero value)")
	}
}

func TestGitToolGating(t *testing.T) {
	gcfg := config.ToolsConfig{Git: config.GitConfig{Enabled: true, Branch: config.GitBranchConfig{Deny: []string{"main"}}}}
	pp := newGatedPuppet(t, Options{Tools: gcfg})
	if !hasTool(pp, "git") {
		t.Error("git should be listed when tools.git.enabled = true")
	}

	gcfg.Git.Enabled = false
	pp2 := newGatedPuppet(t, Options{Tools: gcfg})
	if hasTool(pp2, "git") {
		t.Error("git must NOT be listed when tools.git.enabled = false")
	}

	pp3 := newGatedPuppet(t, Options{})
	if hasTool(pp3, "git") {
		t.Error("git must NOT be listed when tools.git.enabled is false (zero value)")
	}
}

func TestGitOpRefusedWhenDisabled(t *testing.T) {
	gcfg := config.ToolsConfig{Git: config.GitConfig{Enabled: false}}
	pp := newGatedPuppet(t, Options{Tools: gcfg})
	res := pp.gitOp(context.Background(), provider.ToolCall{Name: "git", Args: map[string]string{"op": "status"}})
	if !strings.HasPrefix(res, "error:") || !strings.Contains(res, "disabled") {
		t.Errorf("gitOp when disabled must refuse, got: %s", res)
	}
}

func TestHTTPRequestRefusedWhenDisabled(t *testing.T) {
	cfg := config.ToolsConfig{Http: config.HttpConfig{Enabled: false, MaxBodyBytes: 1024, TimeoutSecs: 5}}
	pp := newGatedPuppet(t, Options{Tools: cfg})
	res := pp.httpRequest(context.Background(), provider.ToolCall{Name: "http_request", Args: map[string]string{"method": "GET", "url": "https://example.com"}})
	if !strings.HasPrefix(res, "error:") || !strings.Contains(res, "disabled") {
		t.Errorf("httpRequest when disabled must refuse, got: %s", res)
	}
}

func TestSetToolsRebuildsToolList(t *testing.T) {
	pp := newGatedPuppet(t, Options{})
	if hasTool(pp, "http_request") || hasTool(pp, "git") {
		t.Fatal("precondition: tools disabled by default in zero Options")
	}
	pp.SetTools(config.ToolsConfig{
		Http: config.HttpConfig{Enabled: true, MaxBodyBytes: 1024, TimeoutSecs: 5},
		Git:  config.GitConfig{Enabled: true},
	})
	if !hasTool(pp, "http_request") || !hasTool(pp, "git") {
		t.Error("SetTools should expose http_request and git after enabling them")
	}
}
