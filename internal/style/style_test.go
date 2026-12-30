package style

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingFiles(t *testing.T) {
	dir := t.TempDir()
	out, err := Load(filepath.Join(dir, "STYLE.md"), filepath.Join(dir, "proj", ".koko", "STYLE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if out != "" {
		t.Errorf("expected empty output, got %q", out)
	}
}

func TestLoadAppendDefault(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "STYLE.md")
	project := filepath.Join(dir, "proj", ".koko", "STYLE.md")
	write(t, global, "always use tabs\n")
	write(t, project, "# Project rules\nthis repo uses 4 spaces\n")

	out, err := Load(global, project)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "always use tabs") || !strings.Contains(out, "this repo uses 4 spaces") {
		t.Errorf("expected both bodies, got %q", out)
	}
	if !strings.Contains(out, global) || !strings.Contains(out, project) {
		t.Errorf("expected source paths in output, got %q", out)
	}
	if strings.Index(out, "always use tabs") > strings.Index(out, "this repo uses 4 spaces") {
		t.Errorf("append mode must put global first, got %q", out)
	}
	if strings.Contains(out, "---") {
		t.Errorf("frontmatter must be stripped from body, got %q", out)
	}
}

func TestLoadOverrideMode(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "STYLE.md")
	project := filepath.Join(dir, "proj", ".koko", "STYLE.md")
	write(t, global, "global rules\n")
	write(t, project, "---\nmode: override\n---\n\nproject-only rules\n")

	out, err := Load(global, project)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "global rules") {
		t.Errorf("override mode must drop global content, got %q", out)
	}
	if !strings.Contains(out, "project-only rules") {
		t.Errorf("override mode must keep project content, got %q", out)
	}
	if strings.Contains(out, "mode:") {
		t.Errorf("frontmatter must not leak into body, got %q", out)
	}
}

func TestLoadOverrideWithoutProjectFile(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "STYLE.md")
	write(t, global, "global rules\n")
	out, err := Load(global, filepath.Join(dir, "nope", ".koko", "STYLE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "global rules") {
		t.Errorf("without project file, global must still apply, got %q", out)
	}
}

func TestLoadUnknownModeFallsBackToAppend(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "STYLE.md")
	project := filepath.Join(dir, "proj", ".koko", "STYLE.md")
	write(t, global, "global rules\n")
	write(t, project, "---\nmode: bogus\n---\n\nproject rules\n")

	out, err := Load(global, project)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "global rules") || !strings.Contains(out, "project rules") {
		t.Errorf("unknown mode should fall back to append, got %q", out)
	}
}

func TestLoadTruncatesOversizedBody(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "STYLE.md")
	write(t, global, strings.Repeat("x", maxBodyBytes+100))
	out, err := Load(global, filepath.Join(dir, "proj", ".koko", "STYLE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > maxBodyBytes+512 {
		t.Errorf("output not capped: %d bytes", len(out))
	}
	if !strings.Contains(out, "truncated") {
		t.Errorf("expected truncation marker, got %d bytes", len(out))
	}
}

func TestLoadOnlyProject(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "proj", ".koko", "STYLE.md")
	write(t, project, "---\nmode: append\n---\n\nproject rules\n")
	out, err := Load(filepath.Join(dir, "STYLE.md"), project)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "project rules") {
		t.Errorf("project-only load failed, got %q", out)
	}
}
