package style

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

const FileName = "STYLE.md"

const maxBodyBytes = 16 * 1024

type Mode string

const (
	Append   Mode = "append"   // global first, then project (default)
	Override Mode = "override" // project file only, global ignored
)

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
