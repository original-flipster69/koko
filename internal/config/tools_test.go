package config

import (
	"strings"
	"testing"
)

func TestToolsDefaults(t *testing.T) {
	cfg := defaultConf()
	if !cfg.Tools.Http.Enabled {
		t.Error("tools.http.enabled should default to true")
	}
	if cfg.Tools.Http.MaxBodyBytes <= 0 || cfg.Tools.Http.TimeoutSecs <= 0 {
		t.Error("tools.http limits should have positive defaults")
	}
	if !cfg.Tools.Git.Enabled {
		t.Error("tools.git.enabled should default to true")
	}
	if !cfg.Sandbox.Exec.OptIn {
		t.Log("exec opt-in defaults to false (expected)")
	}
	if got := cfg.Tools.Git.Branch.Deny; len(got) == 0 || got[0] != "main" {
		t.Errorf("tools.git.branch.deny should default to [main ...], got %v", got)
	}
}

func TestExecOptInDefaultFalse(t *testing.T) {
	if defaultConf().Sandbox.Exec.OptIn {
		t.Error("sandbox.exec.opt_in must default to false")
	}
}

func TestHttpConfigValidate(t *testing.T) {
	bad := []HttpConfig{
		{Enabled: true, MaxBodyBytes: 0, TimeoutSecs: 5},
		{Enabled: true, MaxBodyBytes: 10, TimeoutSecs: 0},
		{Enabled: true, MaxBodyBytes: 10, TimeoutSecs: 5, AllowedHosts: []string{"https://x.com"}},
		{Enabled: true, MaxBodyBytes: 10, TimeoutSecs: 5, DeniedHosts: []string{"bad host"}},
		{Enabled: true, MaxBodyBytes: 10, TimeoutSecs: 5, AllowedHosts: []string{""}},
	}
	for i, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("case %d: expected validation error for %+v", i, c)
		}
	}
	good := HttpConfig{Enabled: true, MaxBodyBytes: 10, TimeoutSecs: 5, AllowedHosts: []string{"api.example.com", "*.example.org:8443"}}
	if err := good.Validate(); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
}

func TestGitConfigValidate(t *testing.T) {
	bad := []GitConfig{
		{Branch: GitBranchConfig{Deny: []string{"bad branch"}}},
		{Branch: GitBranchConfig{Deny: []string{"main~1"}}},
		{Branch: GitBranchConfig{Deny: []string{"a..b"}}},
		{UserEmail: "not-an-email"},
	}
	for i, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("case %d: expected validation error for %+v", i, c)
		}
	}
	good := GitConfig{UserName: "Koko", UserEmail: "koko@localhost", Branch: GitBranchConfig{Deny: []string{"main", "release/*"}}}
	if err := good.Validate(); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
}

func TestDiffToolsChange(t *testing.T) {
	cur := baseConfig()
	cur.Tools.Http.Enabled = true
	cur.Tools.Git.Enabled = true
	next := baseConfig()
	next.Tools.Http.Enabled = true
	next.Tools.Git.Enabled = true
	if d := cur.Diff(next); d.Tools {
		t.Error("no tools change should report Tools=false")
	}
	next.Tools.Http.Enabled = false
	if d := cur.Diff(next); !d.Tools {
		t.Error("tools.http.enabled change should set Tools=true")
	}
	next = baseConfig()
	next.Tools.Http.Enabled = true
	next.Tools.Git.Enabled = true
	next.Tools.Git.AllowedPush = true
	if d := cur.Diff(next); !d.Tools {
		t.Error("tools.git change should set Tools=true")
	}
	next = baseConfig()
	next.Tools.Http.Enabled = true
	next.Tools.Git.Enabled = true
	next.Tools.Git.Branch.Deny = []string{"develop"}
	if d := cur.Diff(next); !d.Tools {
		t.Error("tools.git.branch.deny change should set Tools=true")
	}
}

func TestDiffToolsChangeNotRestart(t *testing.T) {
	cur := baseConfig()
	next := baseConfig()
	next.Tools.Http.Enabled = false
	d := cur.Diff(next)
	if len(d.RestartLabels()) != 0 {
		t.Errorf("tools changes are live-applied, should not need restart: %v", d.RestartLabels())
	}
	if !strings.Contains(strings.Join([]string{"x"}, ""), "x") {
		t.Fail()
	}
}
