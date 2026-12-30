package pushpuppet

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/original-flipster69/koko/internal/provider"
)

type hookProvider struct {
	fakeProvider
	hook func(call int, msgs []provider.Msg) error
}

func (h *hookProvider) ChatStream(ctx context.Context, msgs []provider.Msg, tools []provider.ToolDef, fn func(provider.StreamDelta)) (*provider.Response, error) {
	if err := h.hook(h.calls+1, msgs); err != nil {
		return nil, err
	}
	return h.fakeProvider.ChatStream(ctx, msgs, tools, fn)
}

func within(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock: operation did not finish")
	}
}

func hasUserMsg(msgs []provider.Msg, want string) bool {
	return slices.ContainsFunc(msgs, func(m provider.Msg) bool {
		return m.Role == provider.User && m.Content == want
	})
}

func TestRunReleasesLockOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prov := &hookProvider{hook: func(int, []provider.Msg) error {
		cancel()
		return ctx.Err()
	}}
	var out bytes.Buffer
	pp := newTestPuppet(t, prov, nil, &out)

	if err := pp.Run(ctx, "go"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	within(t, func() {
		if err := pp.SaveSession(t.TempDir()); err != nil {
			t.Errorf("SaveSession: %v", err)
		}
	})
	prov.hook = func(int, []provider.Msg) error { return nil }
	within(t, func() {
		if err := pp.Run(context.Background(), "again"); err != nil {
			t.Errorf("second run: %v", err)
		}
	})
}

func TestQueuedPromptPickedUp(t *testing.T) {
	cases := []struct {
		name       string
		toolRounds int
	}{
		{"after tool round", 1},
		{"after final answer", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var pp *PushPuppet
			seen := false
			prov := &hookProvider{fakeProvider: fakeProvider{maxCallsBeforeText: tc.toolRounds}}
			prov.hook = func(call int, msgs []provider.Msg) error {
				if call == 1 {
					pp.QueueInput("extra")
				}
				if call == 2 {
					seen = hasUserMsg(msgs, "extra")
				}
				return nil
			}
			var out bytes.Buffer
			pp = newTestPuppet(t, prov, nil, &out)
			if err := pp.Run(context.Background(), "go"); err != nil {
				t.Fatal(err)
			}
			if !seen {
				t.Error("queued prompt missing from second model call")
			}
		})
	}
}

func TestQueueDepthEnforced(t *testing.T) {
	var out bytes.Buffer
	pp := newTestPuppet(t, &fakeProvider{}, nil, &out)
	for i := 0; i < MaxQueuedPrompts; i++ {
		if !pp.QueueInput("x") {
			t.Fatalf("prompt %d rejected below the limit", i+1)
		}
	}
	if pp.QueueInput("x") {
		t.Error("prompt accepted above the limit")
	}
	if got := len(pp.TakeQueued()); got != MaxQueuedPrompts {
		t.Errorf("took %d prompts, want %d", got, MaxQueuedPrompts)
	}
}

func TestCompactDoesNotDeadlock(t *testing.T) {
	var out bytes.Buffer
	pp := newTestPuppet(t, &fakeProvider{}, nil, &out)
	pp.addUserInput("one")
	pp.addUserInput("two")
	within(t, func() { pp.Compact() })
}
