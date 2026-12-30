package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func runClaudeStream(t *testing.T, sse string) (*Response, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(sse))
	}))
	t.Cleanup(srv.Close)

	c, err := newClaude("key", "claude-sonnet-4-6", srv.URL, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	resp, err := c.ChatStream(context.Background(), []Msg{{Role: User, Content: "hi"}}, nil, func(d StreamDelta) {
		out.WriteString(d.Text)
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	return resp, out.String()
}

func TestClaudeStreamText(t *testing.T) {
	cases := []struct{ name, start string }{
		{"text in block start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"M"}}
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"istral's path"}}`},
		{"empty block start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Mistral's path"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sse := "data: " + tc.start + `
data: {"type":"content_block_stop","index":0}
data: {"type":"message_stop"}
`
			resp, out := runClaudeStream(t, sse)
			want := "Mistral's path"
			if out != want {
				t.Errorf("streamed = %q, want %q", out, want)
			}
			if resp.Content != want {
				t.Errorf("content = %q, want %q", resp.Content, want)
			}
		})
	}
}
