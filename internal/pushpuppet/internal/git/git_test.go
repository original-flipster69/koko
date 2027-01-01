package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/original-flipster69/koko/internal/config"
)

func testGitConfig() config.GitConfig {
	return config.GitConfig{
		Enabled: true,
		Branch:  config.GitBranchConfig{Deny: []string{"main", "master"}},
	}
}

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	r, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	w, err := r.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Add("README.md"); err != nil {
		t.Fatal(err)
	}
	_, err = w.Commit("initial", &git.CommitOptions{Author: &object.Signature{Name: "t", Email: "t@t"}})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestGitDisabled(t *testing.T) {
	cfg := testGitConfig()
	cfg.Enabled = false
	g := NewGit(t.TempDir(), cfg)
	if _, err := g.Status(); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("expected disabled error, got: %v", err)
	}
}

func TestGitStatusClean(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	out, err := g.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "branch: main") && !strings.Contains(out, "branch: master") {
		t.Errorf("expected branch line, got:\n%s", out)
	}
	if !strings.Contains(out, "clean") {
		t.Errorf("expected clean tree, got:\n%s", out)
	}
}

func TestGitAddCommitLog(t *testing.T) {
	dir := initRepo(t)
	cfg := testGitConfig()
	cfg.AllowedLog = true
	cfg.UserName = "Koko Bot"
	cfg.UserEmail = "[REDACTED:EMAIL]"
	g := NewGit(dir, cfg)

	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("aaa"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := g.Add("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "staged a.txt") {
		t.Errorf("add output: %s", out)
	}
	out, err = g.Commit("add a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "committed") {
		t.Errorf("commit output: %s", out)
	}
	out, err = g.Log("10")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "add a.txt") {
		t.Errorf("log should contain new commit, got:\n%s", out)
	}
}

func TestGitLogDeniedByDefault(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	if _, err := g.Log(""); err == nil {
		t.Fatal("log must be denied by default (allowed_log = false)")
	}
}

func TestGitDiffDeniedByDefault(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	if _, err := g.Diff(context.Background(), "", false); err == nil {
		t.Fatal("diff must be denied by default (allowed_diff = false)")
	}
}

func TestGitDiffWorksWhenAllowed(t *testing.T) {
	dir := initRepo(t)
	cfg := testGitConfig()
	cfg.AllowedDiff = true
	g := NewGit(dir, cfg)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := g.Diff(context.Background(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "-# hi") || !strings.Contains(out, "+# changed") {
		t.Errorf("diff should show the change, got:\n%s", out)
	}
}

func TestGitPushDeniedByDefault(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	_, err := g.Push(context.Background(), "", "feature")
	if err == nil || !strings.Contains(err.Error(), "allowed_push") {
		t.Fatalf("push must be denied by default, got: %v", err)
	}
}

func TestGitPushToDefaultBranchBlocked(t *testing.T) {
	dir := initRepo(t)
	cfg := testGitConfig()
	cfg.AllowedPush = true
	g := NewGit(dir, cfg)
	for _, branch := range []string{"main", "master"} {
		_, err := g.Push(context.Background(), "", branch)
		if err == nil || !strings.Contains(err.Error(), "protected") {
			t.Errorf("push to %s must be blocked by branch.deny, got: %v", branch, err)
		}
	}
}

func TestGitPullDeniedByDefault(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	if _, err := g.Pull(context.Background(), ""); err == nil {
		t.Fatal("pull must be denied by default (allowed_pull = false)")
	}
}

func TestGitBranchCreateDeniedByDefault(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	if _, err := g.Branch("create", "feature"); err == nil {
		t.Fatal("branch create must be denied by default")
	}
}

func TestGitBranchCreateAndSwitch(t *testing.T) {
	dir := initRepo(t)
	cfg := testGitConfig()
	cfg.AllowedNewBranch = true
	cfg.AllowedSwitchBranch = true
	g := NewGit(dir, cfg)
	out, err := g.Branch("create", "feature-x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "created branch feature-x") {
		t.Errorf("create output: %s", out)
	}
	out, err = g.Branch("switch", "feature-x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "switched to branch feature-x") {
		t.Errorf("switch output: %s", out)
	}
	st, err := g.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st, "branch: feature-x") {
		t.Errorf("status should show feature-x, got:\n%s", st)
	}
}

func TestGitConfigEditDeniedByDefault(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	if _, err := g.EditConfig("user.name", "x"); err == nil {
		t.Fatal("config edit must be denied by default (allowed_edit_config = false)")
	}
}

func TestGitConfigEditLocalOnly(t *testing.T) {
	dir := initRepo(t)
	cfg := testGitConfig()
	cfg.AllowedEditConfig = true
	g := NewGit(dir, cfg)
	out, err := g.EditConfig("user.email", "[REDACTED:EMAIL]")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "user.email") {
		t.Errorf("config output: %s", out)
	}
	if _, err := g.EditConfig("core.bare", "true"); err == nil {
		t.Fatal("only user.name/user.email should be supported")
	}
}

func TestGitAddRejectsGlobsAndFlags(t *testing.T) {
	dir := initRepo(t)
	g := NewGit(dir, testGitConfig())
	for _, p := range []string{"*.go", "-f"} {
		if _, err := g.Add(p); err == nil {
			t.Errorf("path %q should be rejected", p)
		}
	}
	if _, err := g.Add("-A"); err != nil {
		t.Errorf("-A is the explicit all-changes form and should work: %v", err)
	}
}

func TestGitNotARepo(t *testing.T) {
	g := NewGit(t.TempDir(), testGitConfig())
	if _, err := g.Status(); err == nil {
		t.Fatal("expected error for non-repo directory")
	}
}
