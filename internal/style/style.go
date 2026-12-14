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

func Load(gPath, pPath string) (string, error) {
	_, gBody, err := read(gPath)
	if err != nil {
		return "", err
	}
	mode, pBody, err := read(pPath)
	if err != nil {
		return "", err
	}

	switch Mode(mode) {
	case "", Append:
		mode = string(Append)
	case Override:
	default:
		slog.Warn("style: unknown mode in project STYLE.md, falling back to append", "mode", mode, "path", pPath)
		mode = string(Append)
	}

	if mode == string(Override) {
		gBody = ""
	}
	if gBody == "" && pBody == "" {
		return "", nil
	}

	var b strings.Builder
	b.WriteString("STYLE & PERSISTENT INSTRUCTIONS\n")
	if gBody != "" {
		fmt.Fprintf(&b, "(from %s)\n%s\n", gPath, gBody)
	}
	if pBody != "" {
		if gBody != "" {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "(from %s)\n%s\n", pPath, pBody)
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
