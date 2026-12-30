package terminal

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/original-flipster69/koko/internal/pushpuppet"
	"github.com/original-flipster69/koko/internal/ui"
)

func Run(
	pp *pushpuppet.PushPuppet,
	kokoDir string,
	splashes []string,
	colonHandler CmdHandler,
	knownCmds []string,
	scheme ui.Scheme,
) error {
	ctx, cancel := context.WithCancel(context.Background())
	confirmCh := make(chan bool, 1)
	w := &tuiWriter{atStart: true}

	pp.SetOutput(w)
	pp.SetConfirm(func(action string) bool {
		w.program.Send(confirmRequestMsg(action))
		select {
		case ok := <-confirmCh:
			return ok
		case <-ctx.Done():
			return false
		}
	})
	pp.SetSuppressSpinner(true)

	m := newModel(pp, ctx, cancel, kokoDir, splashes, colonHandler, confirmCh, knownCmds, scheme)

	p := tea.NewProgram(m, tea.WithAltScreen())
	w.program = p

	if _, err := p.Run(); err != nil {
		cancel()
		return err
	}
	cancel()
	return nil
}
