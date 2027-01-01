package pushpuppet

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	godiff "github.com/go-git/go-git/v5/utils/diff"
	dmp "github.com/sergi/go-diff/diffmatchpatch"
)

// worktreeSnapshot captures the current state of every tracked file so the
// diff renderer can read contents without a storer.
type worktreeSnapshot struct {
	files map[string][]byte
}

// treeFromIndex builds a virtual tree from the repository index (the staged
// state). Diffing HEAD against it yields `git diff --staged`.
func treeFromIndex(r *git.Repository) (*object.Tree, error) {
	idx, err := r.Storer.Index()
	if err != nil {
		return nil, err
	}
	entries := idx.Entries
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	t := &object.Tree{}
	for _, e := range entries {
		mode := e.Mode
		if !validMode(mode) {
			mode = filemode.Regular
		}
		t.Entries = append(t.Entries, object.TreeEntry{Name: e.Name, Mode: mode, Hash: e.Hash})
	}
	return t, nil
}

func validMode(m filemode.FileMode) bool {
	switch m {
	case filemode.Empty, filemode.Regular, filemode.Deprecated, filemode.Executable, filemode.Symlink, filemode.Dir, filemode.Submodule:
		return true
	}
	return false
}

// treeFromWorktree builds a virtual tree from the current worktree contents of
// all tracked files. Diffing HEAD against it yields `git diff` (unstaged
// changes); untracked files are excluded like git does.
func treeFromWorktree(r *git.Repository, w *git.Worktree) (*object.Tree, *worktreeSnapshot, error) {
	st, err := w.Status()
	if err != nil {
		return nil, nil, err
	}
	idx, err := r.Storer.Index()
	if err != nil {
		return nil, nil, err
	}
	t := &object.Tree{}
	snap := &worktreeSnapshot{files: map[string][]byte{}}
	for _, e := range idx.Entries {
		fs := st.File(e.Name)
		if fs.Worktree == '?' {
			continue
		}
		h := e.Hash
		if fs.Worktree == 'M' {
			data, err := readWorktreeFile(w, e.Name)
			if err != nil {
				return nil, nil, err
			}
			snap.files[e.Name] = data
			h = plumbing.ComputeHash(plumbing.BlobObject, data)
		}
		if fs.Worktree == 'D' {
			continue
		}
		t.Entries = append(t.Entries, object.TreeEntry{Name: e.Name, Mode: e.Mode, Hash: h})
	}
	sort.Slice(t.Entries, func(i, j int) bool { return t.Entries[i].Name < t.Entries[j].Name })
	return t, snap, nil
}

func readWorktreeFile(w *git.Worktree, path string) ([]byte, error) {
	f, err := w.Filesystem.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// filterChanges keeps only changes touching path (or files under it).
func filterChanges(changes object.Changes, path string) object.Changes {
	if path == "" {
		return changes
	}
	out := changes[:0]
	for _, c := range changes {
		if c.From.Name == path || c.To.Name == path ||
			strings.HasPrefix(c.From.Name, path+"/") || strings.HasPrefix(c.To.Name, path+"/") {
			out = append(out, c)
		}
	}
	return out
}

// renderDiffFiltered renders the given changes between two trees, reading
// "to" contents from snap for worktree changes and from the storer otherwise.
func renderDiffFiltered(r *git.Repository, snap *worktreeSnapshot, changes object.Changes) (string, error) {
	sort.Sort(changes)
	var b strings.Builder
	for _, c := range changes {
		name := c.To.Name
		if name == "" {
			name = c.From.Name
		}
		oldData, err := treeEntryContent(r, c.From.Tree, c.From.TreeEntry)
		if err != nil {
			return "", err
		}
		newData, err := treeEntryContent(r, c.To.Tree, c.To.TreeEntry)
		if err != nil {
			if snap == nil {
				return "", err
			}
			newData = nil
		}
		if snap != nil {
			if d, ok := snap.files[name]; ok {
				newData = d
			}
		}
		status := "modified"
		if c.From.Name == "" {
			status = "added"
		} else if c.To.Name == "" {
			status = "deleted"
		}
		fmt.Fprintf(&b, "diff --git a/%s b/%s\n", name, name)
		fmt.Fprintf(&b, "--- a/%s\n", name)
		fmt.Fprintf(&b, "+++ b/%s\n", name)
		fmt.Fprintf(&b, "(%s)\n", status)
		diffs := godiff.Do(string(oldData), string(newData))
		for _, d := range diffs {
			switch d.Type {
			case dmp.DiffDelete:
				fmt.Fprintf(&b, "-%s", d.Text)
			case dmp.DiffInsert:
				fmt.Fprintf(&b, "+%s", d.Text)
			default:
				fmt.Fprintf(&b, " %s", d.Text)
			}
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

func treeEntryContent(r *git.Repository, tree *object.Tree, entry object.TreeEntry) ([]byte, error) {
	if tree == nil || entry.Name == "" {
		return nil, nil
	}
	if !entry.Mode.IsFile() {
		return nil, nil
	}
	blob, err := object.GetBlob(r.Storer, entry.Hash)
	if err != nil {
		return nil, err
	}
	rd, err := blob.Reader()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	return io.ReadAll(rd)
}
