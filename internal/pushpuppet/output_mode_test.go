package pushpuppet

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/original-flipster69/koko/internal/provider"
	"github.com/original-flipster69/koko/internal/sandbox"
	"github.com/original-flipster69/koko/internal/ui"
)

// scriptedProvider replays a scripted sequence of responses: the first calls
// request a read_file tool call, the last returns plain text.
type scriptedProvider struct {
	responses []*provider.Response
	calls     int
}

func (f *scriptedProvider) ChatStream(ctx context.Context, msgs []provider.Msg, tools []provider.ToolDef, onDelta func(provider.StreamDelta)) (*provider.Response, error) {
	resp := f.responses[f.calls]
	f.calls++
	if resp.Content != "" && onDelta != nil {
		onDelta(provider.StreamDelta{Text: resp.Content})
	}
	return resp, nil
}

func (f *scriptedProvider) Name() string              { return "fake" }
func (f *scriptedProvider) Model() string             { return "fake-model" }
func (f *scriptedProvider) SetModel(string)           {}
func (f *scriptedProvider) Effort() provider.Effort   { return provider.EffortDefault }
func (f *scriptedProvider) SetEffort(provider.Effort) {}

func newOutputModePuppet(t *testing.T, mode OutputMode, out *bytes.Buffer) (*PushPuppet, string) {
	t.Helper()
	root := t.TempDir()
	mkfile(t, root, "hello.txt")
	sb, err := sandbox.New(root, []string{root}, nil, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, "hello.txt")
	fp := &scriptedProvider{responses: []*provider.Response{
		{
			ToolCalls: []provider.ToolCall{{ID: "1", Name: "read_file", Args: map[string]string{"path": abs}}},
		},
		{Content: "done"},
	}}
	return New(fp, sb, out, nil, Options{
		Scheme:     ui.DefaultScheme(),
		OutputMode: mode,
	}), abs
}

func TestOutputModeGating(t *testing.T) {
	cases := []struct {
		mode       OutputMode
		wantHeader bool // "◇ reading" tool verb header
		wantResult bool // "[Result]" block
		wantReply  bool // streamed assistant text "done"
	}{
		{OutputFull, true, true, true},  // full shows quiet tools too
		{OutputInfo, false, false, true}, // info: read_file is quiet → no header, no result
		{OutputMinimal, false, false, true},
		{OutputQuiet, false, false, true},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		p, _ := newOutputModePuppet(t, c.mode, &buf)
		if err := p.Run(context.Background(), "read the file"); err != nil {
			t.Fatalf("mode %d: run: %v", c.mode, err)
		}
		out := buf.String()
		if got := strings.Contains(out, "◇ reading"); got != c.wantHeader {
			t.Errorf("mode %d: tool header shown=%v, want %v\noutput:\n%s", c.mode, got, c.wantHeader, out)
		}
		if got := strings.Contains(out, "[Result]"); got != c.wantResult {
			t.Errorf("mode %d: tool result shown=%v, want %v\noutput:\n%s", c.mode, got, c.wantResult, out)
		}
		if got := strings.Contains(out, "done"); got != c.wantReply {
			t.Errorf("mode %d: assistant reply shown=%v, want %v\noutput:\n%s", c.mode, got, c.wantReply, out)
		}
	}
}

func TestOutputModeErrorsAlwaysShown(t *testing.T) {
	var buf bytes.Buffer
	p, _ := newOutputModePuppet(t, OutputQuiet, &buf)
	// Point the tool at a protected dir so the result is an error.
	p2 := New(&scriptedProvider{responses: []*provider.Response{
		{ToolCalls: []provider.ToolCall{{ID: "1", Name: "read_file", Args: map[string]string{"path": filepath.Join(p.sandbox.Root(), ".git", "config")}}}},
		{Content: "done"},
	}}, p.sandbox, &buf, nil, Options{Scheme: ui.DefaultScheme(), OutputMode: OutputQuiet})
	if err := p2.Run(context.Background(), "read git config"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "error:") {
		t.Errorf("quiet mode must still show tool errors, got:\n%s", buf.String())
	}
}

func TestSetOutputMode(t *testing.T) {
	var buf bytes.Buffer
	p, _ := newOutputModePuppet(t, OutputInfo, &buf)
	if p.OutputMode() != OutputInfo {
		t.Fatalf("initial mode: got %d, want info", p.OutputMode())
	}
	p.SetOutputMode(OutputFull)
	if p.OutputMode() != OutputFull {
		t.Errorf("after SetOutputMode: got %d, want full", p.OutputMode())
	}
}
