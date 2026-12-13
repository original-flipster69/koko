// Package style loads the persistent STYLE.md instruction files (global
// ~/.koko/STYLE.md and project <sandbox>/.koko/STYLE.md) and renders them
// into a system-prompt section. The files are read only by koko itself —
// the LLM agent never sees them as files, only their rendered content.
package style

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// FileName is the base name of the style file in both config locations.
const FileName = "STYLE.md"

// maxBodyBytes caps a single STYLE.md body before injection so a runaway file
// cannot eat the context window.
const maxBodyBytes = 16 * 1024

type Mode string

const (
	Append   Mode = "append"   // global first, then project (default)
	Override Mode = "override" // project file only, global ignored
)

// Load reads the global and project STYLE.md files and returns the combined
// prompt section (including its heading), or "" when neither file has content.
// Missing files are fine; a file that exists but cannot be read is an error.
// The project file's frontmatter controls the combination:
//
//	---
//	mode: append|override
//	---
//
// An unknown mode falls back to append with a warning.
func Load(globalPath, projectPath string) (string, error) {
	_, globalBody, err := read(globalPath)
	if err != nil {
		return "", err
	}
	mode, projectBody, err := read(projectPath)
	if err != nil {
		return "", err
	}

	switch Mode(mode) {
	case "", Append:
		mode = string(Append)
	case Override:
	default:
		slog.Warn("style: unknown mode in project STYLE.md, falling back to append", "mode", mode, "path", projectPath)
		mode = string(Append)
	}

	if mode == string(Override) {
		globalBody = ""
	}
	if globalBody == "" && projectBody == "" {
		return "", nil
	}

	var b strings.Builder
	b.WriteString("STYLE & PERSISTENT INSTRUCTIONS\n")
	if globalBody != "" {
		fmt.Fprintf(&b, "(from %s)\n%s\n", globalPath, globalBody)
	}
	if projectBody != "" {
		if globalBody != "" {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "(from %s)\n%s\n", projectPath, projectBody)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// read parses one STYLE.md file. It returns the frontmatter mode (may be "")
// and the body with any frontmatter stripped and size-capped. A missing file
// yields empty values and no error.
func read(path string) (mode, body string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", nil
		}
		return "", "", fmt.Errorf("reading %s: %w", path, err)
	}
	mode, body = splitFrontmatter(string(data))
	if len(body) > maxBodyBytes {
		body = body[:maxBodyBytes] + "\n...(truncated)"
	}
	return mode, body, nil
}

// splitFrontmatter extracts a leading "---\n...\n---\n" block. Only the
// "mode" key is interpreted; everything else in the block is ignored.
func splitFrontmatter(raw string) (mode, body string) {
	body = raw
	if !strings.HasPrefix(raw, "---\n") {
		return "", strings.TrimSpace(body)
	}
	rest := raw[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", strings.TrimSpace(body)
	}
	fm := rest[:end]
	rest = rest[end:]
	rest = strings.TrimPrefix(rest, "\n---")
	rest = strings.TrimPrefix(rest, "\n")
	for _, line := range strings.Split(fm, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), "mode") {
			mode = strings.ToLower(strings.Trim(strings.TrimSpace(v), `"'`))
		}
	}
	return mode, strings.TrimSpace(rest)
}
