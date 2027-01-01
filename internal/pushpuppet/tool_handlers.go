package pushpuppet

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/original-flipster69/koko/internal/diff"
	"github.com/original-flipster69/koko/internal/privacy"
	"github.com/original-flipster69/koko/internal/provider"
	"github.com/original-flipster69/koko/internal/sandbox"
	"github.com/original-flipster69/koko/internal/ui"
)

func (p *PushPuppet) requireArgs(tc provider.ToolCall, keys ...string) error {
	var missing []string
	for _, k := range keys {
		if tc.Args[k] == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("HARD FAIL: %s missing required arg(s): %s — reissue with all args (%s)", tc.Name, strings.Join(missing, ", "), strings.Join(keys, ", "))
}

func (p *PushPuppet) readImg(rawPath string, vp sandbox.ValidPath) string {
	data, mime, err := p.editor.ReadImg(vp)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	p.pendingImgs = append(p.pendingImgs, provider.Img{
		Mime: mime,
		Data: encoded,
	})
	return fmt.Sprintf("[image: %s (%s, %d bytes)]", rawPath, mime, len(data))
}

func (p *PushPuppet) execTool(ctx context.Context, tc provider.ToolCall) string {
	t, ok := toolsByName[tc.Name]
	if !ok {
		var toolNames []string
		for _, td := range p.tools {
			toolNames = append(toolNames, td.Name)
		}
		return fmt.Sprintf("unknown tool: %s; available: %s", tc.Name, strings.Join(toolNames, ", "))
	}
	if p.planMode && !t.ReadOnly {
		return fmt.Sprintf("error: plan mode is active — %s is disabled. Present the plan; the user will exit plan mode to apply changes.", tc.Name)
	}
	return t.Handler(p, ctx, tc)
}

func (p *PushPuppet) readFile(ctx context.Context, tc provider.ToolCall) string {
	if err := p.requireArgs(tc, "path"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	rawPath := tc.Args["path"]
	vp, err := p.sandbox.ValidatePath(rawPath)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if _, ok := sandbox.ImgMimeType(rawPath); ok {
		return p.readImg(rawPath, vp)
	}
	content, err := p.editor.Read(vp)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	p.editor.MarkRead(vp, content)
	redacted, count := privacy.Redact(content)
	if count > 0 {
		slog.Warn("privacy redacted", "path", rawPath, "count", count)
	}
	content = redacted
	lines := strings.Split(content, "\n")
	startLine := 1
	endLine := len(lines)
	if v := tc.Args["offset"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			startLine = n
		}
	}
	if v := tc.Args["limit"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			endLine = startLine + n - 1
		}
	}
	if startLine > len(lines) {
		startLine = len(lines)
	}
	if endLine > len(lines) {
		endLine = len(lines)
	}
	if endLine < startLine {
		endLine = startLine
	}
	var numbered strings.Builder
	for i := startLine; i <= endLine; i++ {
		numbered.WriteString(fmt.Sprintf("%d\t%s\n", i, lines[i-1]))
	}
	return fmt.Sprintf("[%s lines %d-%d of %d]\n%s", rawPath, startLine, endLine, len(lines), numbered.String())
}

func (p *PushPuppet) writeFile(ctx context.Context, tc provider.ToolCall) string {
	if err := p.requireArgs(tc, "path"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	rawPath := tc.Args["path"]
	vp, err := p.sandbox.ValidatePath(rawPath)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if found := privacy.Scan(tc.Args["content"]); len(found) > 0 {
		kinds := make([]string, 0, len(found))
		for _, m := range found {
			kinds = append(kinds, m.Kind)
		}
		return fmt.Sprintf("error: refusing to write — content contains apparent privacy (%s). Remove or redact them first.", strings.Join(kinds, ", "))
	}
	oldContent, _ := p.editor.Read(vp)
	overwrite := boolArg(tc.Args["overwrite"])
	if err := p.editor.Write(vp, tc.Args["content"], overwrite); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	d := diff.Unified(oldContent, tc.Args["content"], rawPath)
	if d != "" {
		fmt.Fprint(p.output, p.scheme.ColorDiff(d))
	}
	return fmt.Sprintf("wrote %s", rawPath)
}

func (p *PushPuppet) replaceInFile(ctx context.Context, tc provider.ToolCall) string {
	if err := p.requireArgs(tc, "path", "old_text", "new_text"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	rawPath := tc.Args["path"]
	vp, err := p.sandbox.ValidatePath(rawPath)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if found := privacy.Scan(tc.Args["new_text"]); len(found) > 0 {
		kinds := make([]string, 0, len(found))
		for _, m := range found {
			kinds = append(kinds, m.Kind)
		}
		return fmt.Sprintf("error: refusing to replace — new_text contains apparent privacy (%s). Remove or redact them first.", strings.Join(kinds, ", "))
	}
	oldContent, newContent, err := p.editor.Replace(vp, tc.Args["old_text"], tc.Args["new_text"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	d := diff.Unified(oldContent, newContent, rawPath)
	if d != "" {
		fmt.Fprint(p.output, p.scheme.ColorDiff(d))
	}
	return fmt.Sprintf("updated %s", rawPath)
}

func (p *PushPuppet) deleteFile(ctx context.Context, tc provider.ToolCall) string {
	if err := p.requireArgs(tc, "path"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	rawPath := tc.Args["path"]
	vp, err := p.sandbox.ValidatePath(rawPath)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if err := p.editor.Delete(vp); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return fmt.Sprintf("deleted %s", rawPath)
}

func (p *PushPuppet) renameFile(ctx context.Context, tc provider.ToolCall) string {
	if err := p.requireArgs(tc, "old_path", "new_path"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	rawOld := tc.Args["old_path"]
	rawNew := tc.Args["new_path"]
	vpOld, err := p.sandbox.ValidatePath(rawOld)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	vpNew, err := p.sandbox.ValidatePath(rawNew)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if err := p.editor.Rename(vpOld, vpNew); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return fmt.Sprintf("renamed %s → %s", rawOld, rawNew)
}

func (p *PushPuppet) listDir(ctx context.Context, tc provider.ToolCall) string {
	if err := p.requireArgs(tc, "path"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	rawPath := tc.Args["path"]
	vp, err := p.sandbox.ValidatePath(rawPath)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if boolArg(tc.Args["recursive"]) {
		maxDepth := 3
		if v := tc.Args["depth"]; v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 10 {
				maxDepth = n
			}
		}
		return p.buildTree(vp, "", 0, maxDepth)
	}
	resolved, entries, err := p.editor.List(vp)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	var lines []string
	for _, e := range entries {
		full := filepath.Join(resolved, e.Name())
		if _, err := p.sandbox.ValidatePath(full); err != nil {
			continue
		}
		rel, _ := filepath.Rel(p.sandbox.Root(), full)
		if p.ignore.IsIgnored(rel, e.IsDir()) {
			continue
		}
		lines = append(lines, formatDirEntry(e))
	}
	return strings.Join(lines, "\n")
}

func (p *PushPuppet) verifyCmd(ctx context.Context, tc provider.ToolCall) string {
	if p.verifier == nil {
		return "error: no verification pipeline is configured for this project"
	}
	obs, ran := p.verifier.Verify(ctx, false)
	if !ran {
		return "verification: pipeline has no stages to run"
	}
	return obs
}

func (p *PushPuppet) execCmd(ctx context.Context, tc provider.ToolCall) string {
	if !p.execOptIn {
		return "error: exec_command is not enabled — set sandbox.exec.opt_in = true in the config to expose this tool. Prefer the dedicated http_request and git tools for those workloads."
	}
	if err := p.requireArgs(tc, "command"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	cmdStr := tc.Args["command"]
	if p.cmdPolicy != nil {
		if err := p.cmdPolicy.Check(cmdStr); err != nil {
			return fmt.Sprintf("error: %v", err)
		}
	}
	if p.confirm != nil && !p.confirm(cmdStr) {
		return "command denied by user"
	}
	cmdCtx, cmdCancel := context.WithTimeout(ctx, execWallTimeout)
	defer cmdCancel()
	wrapped := wrapWithUlimit(cmdStr, p.execCPUSecs, p.execMemoryMB, p.execMaxFileMB)
	cmd := p.sandbox.WrapExec(sandbox.NewExecContext(cmdCtx), wrapped)
	cmd.Dir = p.sandbox.Root()
	cmd.WaitDelay = 2 * time.Second
	captured := &boundedBuffer{max: execMaxCapture}
	cmd.Stdout = io.MultiWriter(captured, p.output)
	cmd.Stderr = io.MultiWriter(captured, p.output)
	err := cmd.Run()
	output := strings.TrimRight(captured.String(), "\n")
	if err != nil {
		exitCode := -1
		if cmd.ProcessState != nil {
			exitCode = cmd.ProcessState.ExitCode()
		}
		return fmt.Sprintf("exit %d\n%s", exitCode, output)
	}
	if output == "" {
		return "exit 0 (no output)"
	}
	return output
}

func (p *PushPuppet) httpRequest(ctx context.Context, tc provider.ToolCall) string {
	if p.httpTool == nil || !p.httpTool.Enabled() {
		return "error: http_request is disabled (tools.http.enabled = false)"
	}
	if err := p.requireArgs(tc, "method", "url"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	method := tc.Args["method"]
	rawURL := tc.Args["url"]
	body := tc.Args["body"]
	var headers map[string]string
	if h := tc.Args["headers"]; h != "" {
		if err := json.Unmarshal([]byte(h), &headers); err != nil {
			return fmt.Sprintf("error: headers must be a JSON object: %v", err)
		}
	}
	if p.confirm != nil && !p.confirm(fmt.Sprintf("http %s %s", method, rawURL)) {
		return "http request denied by user"
	}
	out, err := p.httpTool.Request(ctx, method, rawURL, body, headers)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if len(out) > execMaxCapture {
		out = out[:execMaxCapture] + "\n...(output truncated)"
	}
	return out
}

func (p *PushPuppet) gitGate(confirmAction string) (string, bool) {
	if p.gitTool == nil || !p.gitTool.Enabled() {
		return "error: git tools are disabled (tools.git.enabled = false)", false
	}
	if p.confirm != nil && !p.confirm(confirmAction) {
		return "git operation denied by user", false
	}
	return "", true
}

func truncateGit(out string) string {
	if len(out) > execMaxCapture {
		out = out[:execMaxCapture] + "\n...(output truncated)"
	}
	return out
}

func (p *PushPuppet) gitStatus(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate("git status"); !ok {
		return msg
	}
	out, err := p.gitTool.Status()
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitAdd(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate(fmt.Sprintf("git add %s", tc.Args["path"])); !ok {
		return msg
	}
	out, err := p.gitTool.Add(tc.Args["path"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitCommit(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate(fmt.Sprintf("git commit -m %q", tc.Args["message"])); !ok {
		return msg
	}
	out, err := p.gitTool.Commit(tc.Args["message"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitPush(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate(fmt.Sprintf("git push %s %s", tc.Args["remote"], tc.Args["branch"])); !ok {
		return msg
	}
	out, err := p.gitTool.Push(ctx, tc.Args["remote"], tc.Args["branch"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitPull(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate(fmt.Sprintf("git pull %s", tc.Args["remote"])); !ok {
		return msg
	}
	out, err := p.gitTool.Pull(ctx, tc.Args["remote"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitDiff(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate("git diff"); !ok {
		return msg
	}
	out, err := p.gitTool.Diff(ctx, tc.Args["path"], tc.Args["staged"] == "true")
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitLog(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate("git log"); !ok {
		return msg
	}
	out, err := p.gitTool.Log(tc.Args["limit"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitBranch(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate(fmt.Sprintf("git branch %s %s", tc.Args["action"], tc.Args["name"])); !ok {
		return msg
	}
	out, err := p.gitTool.Branch(tc.Args["action"], tc.Args["name"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) gitConfig(ctx context.Context, tc provider.ToolCall) string {
	if msg, ok := p.gitGate(fmt.Sprintf("git config %s %s", tc.Args["key"], tc.Args["value"])); !ok {
		return msg
	}
	out, err := p.gitTool.EditConfig(tc.Args["key"], tc.Args["value"])
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	return truncateGit(out)
}

func (p *PushPuppet) exitPlanMode(ctx context.Context, tc provider.ToolCall) string {
	if !p.planMode {
		return "error: not currently in plan mode"
	}
	plan := tc.Args["plan"]
	if plan == "" {
		return "error: plan argument required"
	}
	md := ui.NewMarkdownStream(p.scheme)
	fmt.Fprintln(p.output)
	fmt.Fprint(p.output, md.Write("## Proposed plan\n\n"+plan+"\n"))
	fmt.Fprint(p.output, md.Flush())
	if p.confirm != nil && p.confirm("apply this plan") {
		p.planMode = false
		return "user approved the plan. Plan mode is now disabled. Proceed with implementation using the full tool set."
	}
	return "user rejected the plan. You remain in plan mode. Revise based on any feedback and call exit_plan_mode again when ready."
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "__pycache__": true,
	".next": true, ".nuxt": true, "dist": true, "build": true,
	".idea": true, ".vscode": true, "vendor": true, ".gradle": true,
	"target": true, ".cache": true, "coverage": true,
}

func (p *PushPuppet) buildTree(dir sandbox.ValidPath, prefix string, depth, maxDepth int) string {
	if depth >= maxDepth {
		return ""
	}
	resolved, entries, err := p.editor.List(dir)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	var visible []os.DirEntry
	for _, e := range entries {
		full := filepath.Join(resolved, e.Name())
		if _, err := p.sandbox.ValidatePath(full); err != nil {
			continue
		}
		rel, _ := filepath.Rel(p.sandbox.Root(), full)
		if p.ignore.IsIgnored(rel, e.IsDir()) {
			continue
		}
		visible = append(visible, e)
	}
	var result strings.Builder
	for i, e := range visible {
		isLast := i == len(visible)-1
		connector := "├── "
		if isLast {
			connector = "└── "
		}
		result.WriteString(prefix + connector + formatDirEntry(e) + "\n")
		if e.IsDir() {
			name := e.Name()
			if skipDirs[name] {
				childPrefix := prefix + "│   "
				if isLast {
					childPrefix = prefix + "    "
				}
				result.WriteString(childPrefix + "└── (skipped)\n")
				continue
			}
			childPrefix := prefix + "│   "
			if isLast {
				childPrefix = prefix + "    "
			}
			childPath, err := p.sandbox.ValidatePath(filepath.Join(string(dir), name))
			if err != nil {
				continue
			}
			sub := p.buildTree(childPath, childPrefix, depth+1, maxDepth)
			result.WriteString(sub)
		}
	}
	return result.String()
}

func (p *PushPuppet) searchFiles(ctx context.Context, tc provider.ToolCall) string {
	if tc.Args["pattern"] == "" {
		for _, alias := range []string{"query", "text", "q", "regex", "search"} {
			if v := tc.Args[alias]; v != "" {
				tc.Args["pattern"] = v
				break
			}
		}
	}
	if err := p.requireArgs(tc, "pattern"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	pattern := tc.Args["pattern"]
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Sprintf("error: invalid regex %q: %v (use regexp.QuoteMeta-style escaping for literal matches)", pattern, err)
	}
	searchRoot := tc.Args["path"]
	if searchRoot == "" {
		searchRoot = p.sandbox.Root()
	}
	if _, err := p.sandbox.ValidatePath(searchRoot); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	contextLines := searchContextLines
	if v := tc.Args["context_lines"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= searchContextLinesMax {
			contextLines = n
		}
	}
	globFilter := tc.Args["glob"]

	searchCtx, searchCancel := context.WithTimeout(ctx, searchTimeout)
	defer searchCancel()

	matchCount := 0
	var results strings.Builder
	_ = filepath.Walk(searchRoot, func(path string, info os.FileInfo, err error) error {
		if searchCtx.Err() != nil || matchCount >= searchMaxMatches {
			return filepath.SkipAll
		}
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(p.sandbox.Root(), path)
		if info.IsDir() {
			if skipDirs[info.Name()] || p.ignore.IsIgnored(rel, true) {
				return filepath.SkipDir
			}
			if _, err := p.sandbox.ValidatePath(path); err != nil {
				return filepath.SkipDir
			}
			return nil
		}
		if p.ignore.IsIgnored(rel, false) {
			return nil
		}
		if _, err := p.sandbox.ValidatePath(path); err != nil {
			return nil
		}
		if info.Size() > searchMaxFileSize {
			return nil
		}
		if globFilter != "" {
			if matched, _ := filepath.Match(globFilter, info.Name()); !matched {
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if matchCount >= searchMaxMatches {
				break
			}
			if !re.MatchString(line) {
				continue
			}
			matchCount++
			start := i - contextLines
			if start < 0 {
				start = 0
			}
			end := i + contextLines
			if end >= len(lines) {
				end = len(lines) - 1
			}
			results.WriteString(fmt.Sprintf("--- %s\n", rel))
			for j := start; j <= end; j++ {
				marker := " "
				if j == i {
					marker = ">"
				}
				results.WriteString(fmt.Sprintf("%s%d\t%s\n", marker, j+1, lines[j]))
			}
		}
		return nil
	})

	if matchCount == 0 {
		if searchCtx.Err() != nil {
			return "search timed out"
		}
		return fmt.Sprintf("no matches for %q", pattern)
	}
	header := fmt.Sprintf("%d matches", matchCount)
	if matchCount >= searchMaxMatches {
		header += " (limit reached, more may exist)"
	}
	redactedResults, _ := privacy.Redact(results.String())
	return fmt.Sprintf("%s:\n%s", header, redactedResults)
}
