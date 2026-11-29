package memories

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRaw(t *testing.T, dir, filename, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0640); err != nil {
		t.Fatal(err)
	}
}

func TestIndex_DerivesFromEntriesWithoutIndexFile(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate memory files created outside koko (hand-edited, copied, synced):
	// no MEMORIES.md exists at all.
	writeRaw(t, dir, "likes-go.md", "---\nname: likes-go\ndescription: prefers go\ntype: user\n---\n\nloves go\n")
	writeRaw(t, dir, "no-desc.md", "---\nname: no-desc\ntype: project\n---\n\nsome body\n")

	idx := store.Index()
	if idx == "" {
		t.Fatal("Index() returned empty even though memory entries exist")
	}
	if !strings.Contains(idx, "[likes-go](likes-go.md) — prefers go") {
		t.Errorf("index missing likes-go entry: %q", idx)
	}
	if !strings.Contains(idx, "[no-desc](no-desc.md) — (no description)") {
		t.Errorf("index missing no-desc entry with fallback description: %q", idx)
	}
}

func TestIndex_ReflectsStaleIndexFile(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Save(Memory{Name: "old", Type: TypeProject, Body: "body"}); err != nil {
		t.Fatal(err)
	}
	// Corrupt the on-disk index; Index() must ignore it.
	writeRaw(t, dir, indexFile, "- [ghost](ghost.md) — stale\n")
	writeRaw(t, dir, "new-one.md", "---\nname: new-one\ntype: feedback\n---\n\nadded by hand\n")

	idx := store.Index()
	if strings.Contains(idx, "ghost") {
		t.Errorf("Index() picked up stale MEMORIES.md content: %q", idx)
	}
	if !strings.Contains(idx, "[new-one](new-one.md)") || !strings.Contains(idx, "[old](old.md)") {
		t.Errorf("Index() missing current entries: %q", idx)
	}
}

func TestIndex_EmptyStore(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if idx := store.Index(); idx != "" {
		t.Errorf("Index() on empty store: got %q, want empty", idx)
	}
}

func TestSave_WritesIndexFileThatMatchesIndex(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(Memory{Name: "a", Description: "d", Type: TypeUser, Body: "b"}); err != nil {
		t.Fatal(err)
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, indexFile))
	if err != nil {
		t.Fatalf("MEMORIES.md not written: %v", err)
	}
	if got := strings.TrimSpace(string(onDisk)); got != store.Index() {
		t.Errorf("on-disk index %q != Index() %q", got, store.Index())
	}
}
