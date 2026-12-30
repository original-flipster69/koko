package terminal

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/original-flipster69/koko/internal/pushpuppet"
	"github.com/original-flipster69/koko/internal/ui"
)

type pushPuppetDoneMsg struct{ err error }
type confirmRequestMsg string
type spinnerTickMsg struct{}
type splashTickMsg struct{}
type statusTickMsg struct{}
type fadeTickMsg struct{}

const splashFrameDuration = 400 * time.Millisecond
const statusSwitchDuration = 16 * time.Second
const fadeTickDuration = 50 * time.Millisecond

var splashSequence = []int{1, 0, 1, 0, 2, 0}

func splashTickCmd() tea.Cmd {
	return tea.Tick(splashFrameDuration, func(time.Time) tea.Msg {
		return splashTickMsg{}
	})
}

func statusTickCmd() tea.Cmd {
	return tea.Tick(statusSwitchDuration, func(time.Time) tea.Msg {
		return statusTickMsg{}
	})
}

func fadeTickCmd() tea.Cmd {
	return tea.Tick(fadeTickDuration, func(time.Time) tea.Msg {
		return fadeTickMsg{}
	})
}

func (m model) toggledStatusLabel() string {
	switch {
	case strings.HasPrefix(m.statusLabel, "effort:"):
		return m.planLabel()
	case strings.HasPrefix(m.statusLabel, "plan:"):
		return m.modelLabel()
	default:
		return fmt.Sprintf("effort: %s", m.effortLabel)
	}
}

func (m model) planLabel() string {
	if m.planModeOn {
		return "plan: 👄 ON"
	}
	return "plan: 🫦 OFF"
}

func (m model) modelLabel() string {
	return fmt.Sprintf("model: %s %s", m.emo4Provder(), m.modelName)
}

func (m model) emo4Provder() string {
	switch m.providerName {
	case "mistral":
		return "🐱"
	case "anthropic":
		return "💥"
	case "ollama":
		return "🦙"
	default:
		return "🏴‍☠️"
	}
}

var (
	zodiac      = []string{"♈︎", "♉︎", "♊︎", "♋︎", "♌︎", "♍︎", "♎︎", "♏︎", "♐︎", "♑︎", "♒︎", "♓︎"}
	transitions = []string{"·", "✧", "•", "✦", "⋆", "✶", "∙", "✱"}
	beats       = []time.Duration{190 * time.Millisecond, 190 * time.Millisecond, 560 * time.Millisecond}
	dots        = []string{"   ", ".  ", ".. ", "..."}
)

type model struct {
	viewport viewport.Model
	input    textarea.Model
	content  *strings.Builder

	pushPuppet *pushpuppet.PushPuppet
	ctx        context.Context
	cancel     context.CancelFunc
	runCancel  context.CancelFunc
	kokoDir    string
	splashes   []string
	splashIdx  int
	splashHit  int
	termWidth  int
	termHeight int

	confirmCh      chan bool
	confirmMode    bool
	confirmText    string
	pushPuppetBusy bool
	cancelling     bool
	ready          bool
	quitting       bool
	spinnerTick    int
	spinnerLabel   string

	cmdHandler      CmdHandler
	knownCmds       map[string]bool
	scheme          ui.Scheme
	effortLabel     string
	planModeOn      bool
	providerName    string
	modelName       string
	statusLabel     string
	statusFade      float64
	statusFadingOut bool
	inputRows       int
	showChrome      bool
}

type CmdHandler func(input string, a *pushpuppet.PushPuppet) (handled bool, prompt string, output string)

func newModel(pp *pushpuppet.PushPuppet, ctx context.Context, cancel context.CancelFunc, kokoDir string, splashes []string, cmdHandler CmdHandler, confirmCh chan bool, knownCmds []string, scheme ui.Scheme) model {
	ta := textarea.New()
	ta.Placeholder = "ask koko anything... (alt+enter or ctrl+j for newline)"
	ta.Focus()
	ta.CharLimit = 8192
	ta.SetHeight(1)
	ta.SetWidth(80)
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	ta.KeyMap.InsertNewline.SetKeys("alt+enter", "ctrl+j", "shift+enter")

	known := make(map[string]bool, len(knownCmds))
	for _, name := range knownCmds {
		known[name] = true
	}

	m := model{
		input:      ta,
		content:    &strings.Builder{},
		pushPuppet: pp,
		ctx:        ctx,
		cancel:     cancel,
		kokoDir:    kokoDir,
		splashes:   splashes,
		confirmCh:  confirmCh,
		cmdHandler: cmdHandler, knownCmds: known,
		scheme:       scheme,
		effortLabel:  pp.Effort().String(),
		planModeOn:   pp.PlanMode(),
		providerName: pp.ProviderName(),
		modelName:    pp.Model(),
		statusLabel:  fmt.Sprintf("effort: %s", pp.Effort().String()),
		statusFade:   1.0,
		showChrome:   pp.OutputMode() >= pushpuppet.OutputInfo,
	}
	return m
}

func (m model) recognizedCommand() (string, bool) {
	in := strings.TrimSpace(m.input.Value())
	if !strings.HasPrefix(in, ":") {
		return "", false
	}
	name := strings.Fields(in)[0]
	if m.knownCmds[name] {
		return name, true
	}
	return "", false
}

func (m model) Init() tea.Cmd {
	cmds := []tea.Cmd{textarea.Blink}
	if len(m.splashes) > 1 {
		cmds = append(cmds, splashTickCmd())
	}
	cmds = append(cmds, statusTickCmd())
	cmds = append(cmds, fadeTickCmd())
	return tea.Batch(cmds...)
}

func spinnerTickCmd(tick int) tea.Cmd {
	phase := tick % 3
	return tea.Tick(beats[phase], func(time.Time) tea.Msg {
		return spinnerTickMsg{}
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.termWidth = msg.Width
		m.termHeight = msg.Height
		ui.SetTermWidth(msg.Width)
		if !m.ready {
			m.viewport = viewport.New(msg.Width, msg.Height-5)
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
		}
		m.input.SetWidth(msg.Width - 6)
		m.resizeInput()
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			if m.pushPuppetBusy && !m.cancelling {
				m.cancelling = true
				m.spinnerLabel = "interrupting"
				if m.runCancel != nil {
					m.runCancel()
				}
				if m.confirmMode {
					m.confirmMode = false
					m.input.Reset()
					m.confirmCh <- false
				}
				return m, nil
			}
			m.quitting = true
			m.cancel()
			return m, tea.Quit

		case tea.KeyPgUp, tea.KeyPgDown, tea.KeyUp, tea.KeyDown:
			var cmd tea.Cmd
			m.viewport, cmd = m.viewport.Update(msg)
			return m, cmd

		case tea.KeyEnter:
			if m.confirmMode {
				answer := strings.TrimSpace(strings.ToLower(m.input.Value()))
				m.input.Reset()
				m.confirmMode = false
				m.confirmCh <- answer == "y" || answer == "yes"
				return m, nil
			}

			input := strings.TrimSpace(m.input.Value())
			if input == "" {
				return m, nil
			}
			if m.pushPuppetBusy && input != "exit" && input != "quit" {
				m.queuePrompt(input)
				return m, nil
			}
			m.input.Reset()
			m.resizeInput()

			if input == "exit" || input == "quit" {
				m.appendOutput("\n" + ui.Goodbye(m.scheme) + "\n")
				m.quitting = true
				m.cancel()
				return m, tea.Quit
			}

			m.echoInput(input, "")

			if strings.HasPrefix(input, ":") && m.cmdHandler != nil {
				handled, prompt, output := m.cmdHandler(input, m.pushPuppet)
				m.scheme = m.pushPuppet.Scheme()
				m.effortLabel = m.pushPuppet.Effort().String()
				m.planModeOn = m.pushPuppet.PlanMode()
				m.providerName = m.pushPuppet.ProviderName()
				m.modelName = m.pushPuppet.Model()
				if strings.HasPrefix(m.statusLabel, "effort:") {
					m.statusLabel = fmt.Sprintf("effort: %s", m.effortLabel)
				} else if strings.HasPrefix(m.statusLabel, "plan:") {
					m.statusLabel = m.planLabel()
				} else if strings.HasPrefix(m.statusLabel, "model:") {
					m.statusLabel = m.modelLabel()
				}
				if output != "" {
					m.appendOutput(output + "\n")
				}
				if handled && prompt == "" {
					return m, nil
				}
				if prompt != "" {
					input = prompt			}
		}
		m.spinnerTick = 0
		cmds := []tea.Cmd{m.startRun(input)}
		if m.showChrome {
			cmds = append(cmds, spinnerTickCmd(0))
		}
		return m, tea.Batch(cmds...)
	}
	case spinnerTickMsg:
		if m.pushPuppetBusy && m.showChrome {
			m.spinnerTick++
			cmds = append(cmds, spinnerTickCmd(m.spinnerTick))
		}
		return m, tea.Batch(cmds...)

	case splashTickMsg:
		if m.splashHit < len(splashSequence) {
			m.splashIdx = splashSequence[m.splashHit]
			m.splashHit++
			m.syncViewport()
			if m.splashHit < len(splashSequence) {
				return m, splashTickCmd()
			}
		}
		return m, nil

	case statusTickMsg:
		m.statusFadingOut = true
		cmds = append(cmds, statusTickCmd(), fadeTickCmd())
		return m, tea.Batch(cmds...)

	case fadeTickMsg:
		if m.statusFadingOut {
			m.statusFade -= 0.2
			if m.statusFade <= 0.0 {
				m.statusFade = 0.0
				m.statusFadingOut = false
				m.statusLabel = m.toggledStatusLabel()
			}
			cmds = append(cmds, fadeTickCmd())
		} else if m.statusFade < 1.0 {
			m.statusFade += 0.04
			if m.statusFade >= 1.0 {
				m.statusFade = 1.0
			} else {
				cmds = append(cmds, fadeTickCmd())
			}
		}
		return m, tea.Batch(cmds...)

	case outputMsg:
		atBottom := m.viewport.AtBottom()
		m.content.WriteString(string(msg))
		m.syncViewport()
		if atBottom {
			m.viewport.GotoBottom()
		}
		return m, nil

	case pushPuppetDoneMsg:
		interrupted := m.cancelling
		m.pushPuppetBusy = false
		m.cancelling = false
		if interrupted {
			m.appendOutput(fmt.Sprintf("\n%s%sinterrupted%s\n", ui.Dim, m.scheme.Muted, ui.Reset))
		} else if msg.err != nil {
			m.appendOutput("\n" + m.scheme.Error(msg.err.Error()) + "\n")
		} else if m.showChrome {
			m.appendOutput(m.scheme.TokenStats(m.pushPuppet.TotalInput, m.pushPuppet.TotalOutput) + "\n")
		}
		_ = m.pushPuppet.SaveSession(m.kokoDir)
		queued := m.pushPuppet.TakeQueued()
		if len(queued) == 0 {
			return m, nil
		}
		if interrupted || msg.err != nil {
			m.appendOutput(m.scheme.Info("queue", fmt.Sprintf("discarded %d queued prompt(s)", len(queued))) + "\n")
			return m, nil
		}
		run := m.startRun(strings.Join(queued, "\n\n"))
		return m, run

	case confirmRequestMsg:
		if m.cancelling {
			m.confirmCh <- false
			return m, nil
		}
		m.confirmMode = true
		m.confirmText = string(msg)
		m.input.Reset()
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	cmds = append(cmds, cmd)
	m.resizeInput()

	return m, tea.Batch(cmds...)
}

func (m *model) startRun(in string) tea.Cmd {
	m.pushPuppetBusy = true
	m.cancelling = false
	m.spinnerLabel = m.pushPuppet.ThinkingVerb()
	ctx, cancel := context.WithCancel(m.ctx)
	m.runCancel = cancel
	pp := m.pushPuppet
	return func() tea.Msg {
		defer cancel()
		return pushPuppetDoneMsg{err: pp.Run(ctx, in)}
	}
}

func (m *model) queuePrompt(in string) {
	switch {
	case m.cancelling:
		return
	case strings.HasPrefix(in, ":"):
		m.appendOutput("\n" + m.scheme.Info("queue", "commands can't run while koko is working") + "\n")
	case !m.pushPuppet.QueueInput(in):
		m.appendOutput("\n" + m.scheme.Info("queue", fmt.Sprintf("queue full (max %d), try again shortly", pushpuppet.MaxQueuedPrompts)) + "\n")
	default:
		m.input.Reset()
		m.resizeInput()
		m.echoInput(in, " (queued)")
	}
}

func (m *model) echoInput(in, suffix string) {
	lines := strings.Split("▼ "+in, "\n")
	display := lines[0]
	if len(lines) > 1 {
		display += fmt.Sprintf(" (+%d lines)", len(lines)-1)
	}
	block := userEchoStyle.Width(m.viewport.Width - 2).Render(display + suffix)
	m.appendOutput("\n" + block + "\n\n")
}

const maxInputLines = 8

func (m *model) resizeInput() {
	m.input.SetHeight(maxInputLines)
	rows := contentRows(m.input.View())
	if rows < 1 {
		rows = 1
	}
	if rows > maxInputLines {
		rows = maxInputLines
	}
	m.inputRows = rows
	if m.termHeight > 0 {
		h := m.termHeight - 4 - rows
		if h < 1 {
			h = 1
		}
		m.viewport.Height = h
	}
	m.syncViewport()
}

func cropLines(s string, n int) string {
	if n < 1 {
		n = 1
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

func contentRows(view string) int {
	n := 0
	for i, line := range strings.Split(view, "\n") {
		if strings.TrimSpace(stripANSI(line)) != "" {
			n = i + 1
		}
	}
	return n
}

func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (m *model) appendOutput(s string) {
	m.content.WriteString(s)
	m.syncViewport()
	m.viewport.GotoBottom()
}

func (m *model) syncViewport() {
	splash := ""
	if m.splashIdx < len(m.splashes) {
		splash = m.splashes[m.splashIdx]
	}
	content := splash + m.content.String()
	if m.viewport.Width > 0 {
		content = lipgloss.NewStyle().Width(m.viewport.Width).Render(content)
	}
	m.viewport.SetContent(content)
}

func (m model) spinnerView() string {
	i := m.spinnerTick
	phase := i % 3
	cycle := i / 3
	var frame string
	switch phase {
	case 0:
		frame = transitions[(2*cycle)%len(transitions)]
	case 1:
		frame = transitions[(2*cycle+1)%len(transitions)]
	case 2:
		frame = zodiac[cycle%len(zodiac)]
	}
	dot := dots[cycle%len(dots)]
	return fmt.Sprintf("%s%s%-2s%s %s%s%s%s", ui.Bold, m.scheme.Primary, frame, ui.Reset, m.scheme.Primary, m.spinnerLabel, dot, ui.Reset)
}

var inputBarStyle = lipgloss.NewStyle().
	BorderStyle(lipgloss.NormalBorder()).
	BorderTop(true).
	BorderForeground(lipgloss.Color("135"))

var userEchoStyle = lipgloss.NewStyle().
	Background(lipgloss.Color("234")).
	Foreground(lipgloss.Color("141")).
	Padding(0, 1)

var statusLabelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

func slideStatusFooter(termWidth int, label string, progress float64) string {
	if progress < 0.0 {
		progress = 0.0
	}
	if progress > 1.0 {
		progress = 1.0
	}
	runes := []rune(fmt.Sprintf("%s ", label))
	visible := int(progress*float64(len(runes)) + 0.5)
	if visible <= 0 {
		return lipgloss.NewStyle().Width(termWidth).Render("")
	}
	if visible > len(runes) {
		visible = len(runes)
	}
	shown := statusLabelStyle.Render(string(runes[:visible]))
	return lipgloss.PlaceHorizontal(termWidth, lipgloss.Right, shown)
}

func (m model) View() string {
	if !m.ready {
		return "loading..."
	}
	if m.quitting {
		return ""
	}

	var statusLine string
	if m.pushPuppetBusy && m.showChrome {
		statusLine = fmt.Sprintf("  %s", m.spinnerView())
	}

	inputView := cropLines(m.input.View(), m.inputRows)

	var inputLine string
	if m.confirmMode {
		inputLine = fmt.Sprintf("  %srun:%s %s  [y/N] %s", m.scheme.Secondary, ui.Reset, m.confirmText, inputView)
	} else if name, ok := m.recognizedCommand(); ok {
		inputLine = fmt.Sprintf("%s%s▶ %s%s%s", ui.Bold, m.scheme.Label, name, ui.Reset, strings.Replace(inputView, name, "", 1))
	} else {
		inputLine = fmt.Sprintf("%s▶%s %s", m.scheme.Primary, ui.Reset, inputView)
	}

	footer := slideStatusFooter(m.termWidth, m.statusLabel, m.statusFade)

	return m.viewport.View() + "\n" + statusLine + "\n" + inputBarStyle.Render(inputLine) + "\n" + footer
}
