package pushpuppet

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/original-flipster69/koko/internal/provider"
	"github.com/original-flipster69/koko/internal/sandbox"
	"github.com/original-flipster69/koko/internal/ui"
)

// fakeProvider issues a read-only tool call every round until maxCallsBeforeText
// is exceeded, then finishes naturally with plain text.
type fakeProvider struct {
	calls              int
	maxCallsBeforeText int
}

func (f *fakeProvider) ChatStream(_ context.Context, _ []provider.Msg, _ []provider.ToolDef, _ func(provider.StreamDelta)) (*provider.Response, error) {
	f.calls++
	if f.calls > f.maxCallsBeforeText {
		return &provider.Response{Content: "done"}, nil
	}
	return &provider.Response{
		ToolCalls: []provider.ToolCall{{ID: fmt.Sprintf("c%d", f.calls), Name: "list_memories", Args: map[string]string{}}},
	}, nil
}

func (f *fakeProvider) Name() string                 { return "fake" }
func (f *fakeProvider) Model() string                { return "fake-model" }
func (f *fakeProvider) SetModel(string)              {}
func (f *fakeProvider) Effort() provider.Effort      { return provider.EffortDefault }
func (f *fakeProvider) SetEffort(provider.Effort)    {}

func newTestPuppet(t *testing.T, prov provider.Provider, confirm confirmFunc, out *bytes.Buffer) *PushPuppet {
	t.Helper()
	sb, err := sandbox.New(t.TempDir(), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	pp := New(prov, sb, out, confirm, Options{Scheme: ui.DefaultScheme(), MaxToolRounds: defaultMaxToolRounds})
	pp.SetSuppressSpinner(true)
	return pp
}

func TestRunRoundLimitDeclineKeepsHardCut(t *testing.T) {
	prov := &fakeProvider{maxCallsBeforeText: 1 << 30} // never finishes naturally
	var out bytes.Buffer
	confirmCalls := 0
	pp := newTestPuppet(t, prov, func(action string) bool {
		confirmCalls++
		if !strings.Contains(action, "tool rounds") {
			t.Errorf("confirm action should mention tool rounds, got %q", action)
		}
		return false
	}, &out)

	if err := pp.Run(context.Background(), "go"); err != nil {
		t.Fatal(err)
	}
	if prov.calls != defaultMaxToolRounds {
		t.Errorf("declined continuation: got %d rounds, want %d", prov.calls, defaultMaxToolRounds)
	}
	if confirmCalls != 1 {
		t.Errorf("confirm called %d times, want 1", confirmCalls)
	}
	if !strings.Contains(out.String(), fmt.Sprintf("stopped at %d tool rounds", defaultMaxToolRounds)) {
		t.Errorf("output should report the stop at %d rounds, got:\n%s", defaultMaxToolRounds, out.String())
	}
}

func TestRunRoundLimitContinueExtendsRounds(t *testing.T) {
	prov := &fakeProvider{maxCallsBeforeText: 1 << 30}
	var out bytes.Buffer
	confirmCalls := 0
	pp := newTestPuppet(t, prov, func(action string) bool {
		confirmCalls++
		return confirmCalls == 1 // continue once, then decline
	}, &out)

	if err := pp.Run(context.Background(), "go"); err != nil {
		t.Fatal(err)
	}
	if want := 2 * defaultMaxToolRounds; prov.calls != want {
		t.Errorf("accepted once: got %d rounds, want %d", prov.calls, want)
	}
	if confirmCalls != 2 {
		t.Errorf("confirm called %d times, want 2", confirmCalls)
	}
	if !strings.Contains(out.String(), fmt.Sprintf("stopped at %d tool rounds", 2*defaultMaxToolRounds)) {
		t.Errorf("output should report the stop at %d rounds, got:\n%s", 2*defaultMaxToolRounds, out.String())
	}
}

func TestRunRoundLimitNilConfirmHardCut(t *testing.T) {
	prov := &fakeProvider{maxCallsBeforeText: 1 << 30}
	var out bytes.Buffer
	pp := newTestPuppet(t, prov, nil, &out)

	if err := pp.Run(context.Background(), "go"); err != nil {
		t.Fatal(err)
	}
	if prov.calls != defaultMaxToolRounds {
		t.Errorf("nil confirm: got %d rounds, want %d", prov.calls, defaultMaxToolRounds)
	}
}

func TestRunFinishesNaturallyBeforeLimit(t *testing.T) {
	prov := &fakeProvider{maxCallsBeforeText: 3} // 3 tool rounds, then plain text
	var out bytes.Buffer
	confirmCalls := 0
	pp := newTestPuppet(t, prov, func(action string) bool {
		confirmCalls++
		return true
	}, &out)

	if err := pp.Run(context.Background(), "go"); err != nil {
		t.Fatal(err)
	}
	if prov.calls != 4 {
		t.Errorf("got %d LLM calls, want 4 (3 tool rounds + final text)", prov.calls)
	}
	if confirmCalls != 0 {
		t.Errorf("confirm must not be called when the run finishes naturally, called %d times", confirmCalls)
	}
	if strings.Contains(out.String(), "stopped at") {
		t.Errorf("natural finish must not print the round-limit notice, got:\n%s", out.String())
	}
}
