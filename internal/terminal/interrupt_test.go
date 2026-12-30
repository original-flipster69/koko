package terminal

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCtrlCReleasesConfirm(t *testing.T) {
	m := newTestModel(nil)
	m.content = &strings.Builder{}
	m.confirmCh = make(chan bool, 1)
	m.confirmMode = true
	m.pushPuppetBusy = true
	cancelled := false
	m.runCancel = func() { cancelled = true }

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	got := next.(model)
	if !cancelled || !got.cancelling || got.confirmMode {
		t.Fatalf("cancelled=%v cancelling=%v confirmMode=%v", cancelled, got.cancelling, got.confirmMode)
	}
	select {
	case ok := <-m.confirmCh:
		if ok {
			t.Error("interrupt must deny the pending confirmation")
		}
	default:
		t.Fatal("pending confirmation was not released")
	}

	got.Update(confirmRequestMsg("late"))
	select {
	case ok := <-m.confirmCh:
		if ok {
			t.Error("late confirmation must be denied")
		}
	default:
		t.Fatal("late confirmation was not released")
	}
}
