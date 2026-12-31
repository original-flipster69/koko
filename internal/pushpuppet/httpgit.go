package pushpuppet

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/original-flipster69/koko/internal/provider"
)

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

func (p *PushPuppet) gitOp(ctx context.Context, tc provider.ToolCall) string {
	if p.gitTool == nil || !p.gitTool.Enabled() {
		return "error: git tool is disabled (tools.git.enabled = false)"
	}
	if err := p.requireArgs(tc, "op"); err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	op := strings.ToLower(strings.TrimSpace(tc.Args["op"]))
	confirmAction := fmt.Sprintf("git %s", op)
	if p.confirm != nil && !p.confirm(confirmAction) {
		return "git operation denied by user"
	}
	out, err := p.gitTool.Run(ctx, op, tc.Args)
	if err != nil {
		return fmt.Sprintf("error: %v", err)
	}
	if len(out) > execMaxCapture {
		out = out[:execMaxCapture] + "\n...(output truncated)"
	}
	return out
}
