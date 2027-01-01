package pushpuppet

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	gitcfg "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"

	"github.com/original-flipster69/koko/internal/config"
)

const (
	GitOpStatus = "status"
	GitOpAdd    = "add"
	GitOpCommit = "commit"
	GitOpPush   = "push"
	GitOpPull   = "pull"
	GitOpDiff   = "diff"
	GitOpLog    = "log"
	GitOpBranch = "branch"
	GitOpConfig = "config"

	gitMaxLogEntries    = 100
	gitMaxDiffBytes     = 256 * 1024
	gitMaxStatusEntries = 500
)

// Git is the hardened git tool. It uses go-git (a pure-Go library), never the
// git CLI, and enforces per-operation permissions plus default-branch push
// protection from the config.
type Git struct {
	cfg  config.GitConfig
	root string
	// open is replaceable in tests.
	open func() (*git.Repository, error)
}

func NewGit(root string, cfg config.GitConfig) *Git {
	return &Git{
		cfg:  cfg,
		root: root,
		open: func() (*git.Repository, error) {
			return git.PlainOpenWithOptions(root, &git.PlainOpenOptions{DetectDotGit: false})
		},
	}
}

func (g *Git) Enabled() bool { return g.cfg.Enabled }

// Run executes one git operation. op is one of status/add/commit/push/pull/
// diff/log/branch/config; args carries op-specific parameters.
func (g *Git) Run(ctx context.Context, op string, args map[string]string) (string, error) {
	if !g.cfg.Enabled {
		return "", fmt.Errorf("git tool is disabled (tools.git.enabled = false)")
	}
	r, err := g.open()
	if err != nil {
		return "", fmt.Errorf("opening repository at %s: %w", g.root, err)
	}
	switch op {
	case GitOpStatus:
		return g.status(r)
	case GitOpAdd:
		return g.add(r, args["path"])
	case GitOpCommit:
		return g.commit(r, args["message"])
	case GitOpPush:
		return g.push(ctx, r, args["remote"], args["branch"])
	case GitOpPull:
		return g.pull(ctx, r, args["remote"])
	case GitOpDiff:
		return g.diff(ctx, r, args["path"], args["staged"] == "true")
	case GitOpLog:
		return g.log(r, args["limit"])
	case GitOpBranch:
		return g.branch(r, args)
	case GitOpConfig:
		return g.editConfig(r, args["key"], args["value"])
	default:
		return "", fmt.Errorf("unknown git operation %q (supported: status, add, commit, push, pull, diff, log, branch, config)", op)
	}
}

func (g *Git) status(r *git.Repository) (string, error) {
	w, err := r.Worktree()
	if err != nil {
		return "", err
	}
	st, err := w.Status()
	if err != nil {
		return "", err
	}
	head, headErr := r.Head()
	branch := "(detached HEAD)"
	if headErr == nil {
		branch = head.Name().Short()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "branch: %s\n", branch)
	if st.IsClean() {
		b.WriteString("working tree clean\n")
		return b.String(), nil
	}
	paths := make([]string, 0, len(st))
	for p := range st {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if len(paths) > gitMaxStatusEntries {
		fmt.Fprintf(&b, "(%d entries, showing first %d)\n", len(paths), gitMaxStatusEntries)
		paths = paths[:gitMaxStatusEntries]
	}
	for _, p := range paths {
		fs := st.File(p)
		fmt.Fprintf(&b, "%c%c %s\n", fs.Staging, fs.Worktree, p)
	}
	return b.String(), nil
}

func (g *Git) add(r *git.Repository, path string) (string, error) {
	w, err := r.Worktree()
	if err != nil {
		return "", err
	}
	if path == "" || path == "." || path == "-A" || path == "--all" {
		if err := w.AddWithOptions(&git.AddOptions{All: true}); err != nil {
			return "", fmt.Errorf("git add -A: %w", err)
		}
		return "staged all changes", nil
	}
	if strings.ContainsAny(path, "*?[") || strings.HasPrefix(path, "-") {
		return "", fmt.Errorf("path %q rejected: globs and flags are not supported, stage files explicitly", path)
	}
	if _, err := w.Add(path); err != nil {
		return "", fmt.Errorf("git add %s: %w", path, err)
	}
	return fmt.Sprintf("staged %s", path), nil
}

func (g *Git) commit(r *git.Repository, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", fmt.Errorf("commit message must not be empty")
	}
	w, err := r.Worktree()
	if err != nil {
		return "", err
	}
	opts := &git.CommitOptions{}
	if g.cfg.UserName != "" || g.cfg.UserEmail != "" {
		opts.Author = &object.Signature{
			Name:  g.cfg.UserName,
			Email: g.cfg.UserEmail,
			When:  time.Now(),
		}
	}
	hash, err := w.Commit(message, opts)
	if err != nil {
		return "", fmt.Errorf("git commit: %w", err)
	}
	return fmt.Sprintf("committed %s", hash.String()[:7]), nil
}

func (g *Git) push(ctx context.Context, r *git.Repository, remote, branch string) (string, error) {
	if !g.cfg.AllowedPush {
		return "", fmt.Errorf("push is not allowed (tools.git.allowed_push = false)")
	}
	if remote == "" {
		remote = "origin"
	}
	var refName plumbing.ReferenceName
	if branch != "" {
		refName = plumbing.NewBranchReferenceName(branch)
	} else {
		head, err := r.Head()
		if err != nil {
			return "", fmt.Errorf("reading HEAD: %w", err)
		}
		if !head.Name().IsBranch() {
			return "", fmt.Errorf("HEAD is detached; refusing to push without an explicit branch")
		}
		refName = head.Name()
	}
	if err := g.checkBranchAllowed(refName.Short()); err != nil {
		return "", err
	}
	err := r.PushContext(ctx, &git.PushOptions{
		RemoteName: remote,
		RefSpecs:   []gitcfg.RefSpec{gitcfg.RefSpec(refName.String() + ":" + refName.String())},
	})
	if errors.Is(err, git.NoErrAlreadyUpToDate) {
		return fmt.Sprintf("push %s: already up to date", refName.Short()), nil
	}
	if err != nil {
		return "", fmt.Errorf("git push %s %s: %w", remote, refName.Short(), err)
	}
	return fmt.Sprintf("pushed %s to %s", refName.Short(), remote), nil
}

func (g *Git) pull(ctx context.Context, r *git.Repository, remote string) (string, error) {
	if !g.cfg.AllowedPull {
		return "", fmt.Errorf("pull is not allowed (tools.git.allowed_pull = false)")
	}
	if remote == "" {
		remote = "origin"
	}
	w, err := r.Worktree()
	if err != nil {
		return "", err
	}
	err = w.PullContext(ctx, &git.PullOptions{RemoteName: remote})
	switch {
	case err == nil:
		return fmt.Sprintf("pulled %s (fast-forward)", remote), nil
	case errors.Is(err, git.NoErrAlreadyUpToDate):
		return fmt.Sprintf("pull %s: already up to date", remote), nil
	case errors.Is(err, git.ErrNonFastForwardUpdate):
		if !g.cfg.AllowedAutoMerge {
			return "", fmt.Errorf("pull %s would require a merge (histories diverged) and automatic merge is disabled (tools.git.allowed_auto_merge = false) — resolve manually", remote)
		}
		return "", fmt.Errorf("pull %s: merge conflict — the built-in git library cannot auto-resolve conflicts; resolve manually", remote)
	default:
		return "", fmt.Errorf("git pull %s: %w", remote, err)
	}
}

// diff produces a unified diff of the working tree (or the staged index) against
// HEAD, optionally limited to a single path. Built from go-git tree diffs, not
// by shelling out to git.
func (g *Git) diff(ctx context.Context, r *git.Repository, path string, staged bool) (string, error) {
	if !g.cfg.AllowedDiff {
		return "", fmt.Errorf("diff is not allowed (tools.git.allowed_diff = false)")
	}
	w, err := r.Worktree()
	if err != nil {
		return "", err
	}
	head, err := r.Head()
	if err != nil {
		return "", fmt.Errorf("reading HEAD: %w", err)
	}
	headCommit, err := r.CommitObject(head.Hash())
	if err != nil {
		return "", err
	}
	headTree, err := headCommit.Tree()
	if err != nil {
		return "", err
	}

	var toTree *object.Tree
	var snap *worktreeSnapshot
	if staged {
		toTree, err = treeFromIndex(r)
	} else {
		toTree, snap, err = treeFromWorktree(r, w)
	}
	if err != nil {
		return "", err
	}

	changes, err := object.DiffTreeContext(ctx, headTree, toTree)
	if err != nil {
		return "", fmt.Errorf("computing diff: %w", err)
	}
	changes = filterChanges(changes, path)
	if len(changes) == 0 {
		return "no changes", nil
	}
	out, err := renderDiffFiltered(r, snap, changes)
	if err != nil {
		return "", err
	}
	if len(out) > gitMaxDiffBytes {
		out = out[:gitMaxDiffBytes] + fmt.Sprintf("\n...(diff truncated at %d bytes)", gitMaxDiffBytes)
	}
	return out, nil
}

func (g *Git) log(r *git.Repository, limit string) (string, error) {
	if !g.cfg.AllowedLog {
		return "", fmt.Errorf("log is not allowed (tools.git.allowed_log = false)")
	}
	n := gitMaxLogEntries
	if limit != "" {
		if _, err := fmt.Sscanf(limit, "%d", &n); err != nil || n <= 0 {
			return "", fmt.Errorf("invalid limit %q", limit)
		}
		if n > gitMaxLogEntries {
			n = gitMaxLogEntries
		}
	}
	iter, err := r.Log(&git.LogOptions{Order: git.LogOrderCommitterTime})
	if err != nil {
		return "", err
	}
	defer iter.Close()
	var b strings.Builder
	count := 0
	err = iter.ForEach(func(c *object.Commit) error {
		if count >= n {
			return storer.ErrStop
		}
		subject := strings.Join(strings.Fields(c.Message), " ")
		if len(subject) > 120 {
			subject = subject[:120] + "…"
		}
		fmt.Fprintf(&b, "%s %s  %s\n", c.Hash.String()[:7], c.Author.When.Format("2006-01-02 15:04"), subject)
		count++
		return nil
	})
	if err != nil && !errors.Is(err, storer.ErrStop) {
		return "", err
	}
	if count == 0 {
		return "no commits", nil
	}
	return b.String(), nil
}

func (g *Git) branch(r *git.Repository, args map[string]string) (string, error) {
	name := args["name"]
	if name == "" {
		return "", fmt.Errorf("branch name required")
	}
	if err := g.checkBranchAllowed(name); err != nil {
		return "", err
	}
	action := args["action"]
	switch action {
	case "create":
		if !g.cfg.AllowedNewBranch {
			return "", fmt.Errorf("creating branches is not allowed (tools.git.allowed_new_branch = false)")
		}
		head, err := r.Head()
		if err != nil {
			return "", err
		}
		ref := plumbing.NewBranchReferenceName(name)
		if err := r.Storer.SetReference(plumbing.NewHashReference(ref, head.Hash())); err != nil {
			return "", fmt.Errorf("creating branch: %w", err)
		}
		return fmt.Sprintf("created branch %s at %s", name, head.Hash().String()[:7]), nil
	case "switch", "checkout", "":
		if !g.cfg.AllowedSwitchBranch {
			return "", fmt.Errorf("switching branches is not allowed (tools.git.allowed_switch_branch = false)")
		}
		w, err := r.Worktree()
		if err != nil {
			return "", err
		}
		if err := w.Checkout(&git.CheckoutOptions{Branch: plumbing.NewBranchReferenceName(name)}); err != nil {
			return "", fmt.Errorf("switching to branch %s: %w", name, err)
		}
		return fmt.Sprintf("switched to branch %s", name), nil
	default:
		return "", fmt.Errorf("unknown branch action %q (use create or switch)", action)
	}
}

func (g *Git) editConfig(r *git.Repository, key, value string) (string, error) {
	if !g.cfg.AllowedEditConfig {
		return "", fmt.Errorf("editing git config is not allowed (tools.git.allowed_edit_config = false)")
	}
	if key == "" {
		return "", fmt.Errorf("config key required (local repository config only)")
	}
	cfg, err := r.Config()
	if err != nil {
		return "", err
	}
	switch key {
	case "user.name":
		cfg.User.Name = value
	case "user.email":
		cfg.User.Email = value
	default:
		return "", fmt.Errorf("config key %q not supported (only user.name and user.email, local config)", key)
	}
	if err := r.SetConfig(cfg); err != nil {
		return "", fmt.Errorf("writing local config: %w", err)
	}
	return fmt.Sprintf("set local config %s = %q", key, value), nil
}

// checkBranchAllowed denies operations on branches listed in
// tools.git.branch.deny (main/master by default) — this is what thwarts
// accidental pushes to the default branch.
func (g *Git) checkBranchAllowed(branch string) error {
	for _, d := range g.cfg.Branch.Deny {
		if branch == d || strings.HasPrefix(branch, d+"/") {
			return fmt.Errorf("branch %q is protected (tools.git.branch.deny) — operations on the default branch are blocked by default", branch)
		}
	}
	return nil
}
