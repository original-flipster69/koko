package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/original-flipster69/koko/internal/ui"
)

type koko struct{}

func (k koko) name() string { return "koko" }
func (k koko) desc() string { return "Print the koko mascot" }
func (k koko) args() string { return "" }
func (k koko) group() string { return grpGeneral }
func (k koko) do(opts cmdOpts) string {
	return "\n" + ui.Mascot(opts.scheme())
}

type clear struct{}

func (c clear) name() string { return "clear" }
func (c clear) desc() string { return "Reset conversation history" }
func (c clear) args() string { return "" }
func (c clear) group() string { return grpSession }
func (c clear) do(opts cmdOpts) string {
	opts.a.ClearHistory()
	return opts.scheme().Info("cleared", "conversation history reset")
}

type undo struct{}

func (u undo) name() string { return "undo" }
func (u undo) desc() string { return "Revert last file change" }
func (u undo) args() string { return "" }
func (u undo) group() string { return grpSession }
func (u undo) do(opts cmdOpts) string {
	path, err := opts.a.Undo()
	switch {
	case err != nil:
		return opts.scheme().Error(fmt.Sprintf("undo failed: %v", err))
	case path == "":
		return opts.scheme().Info("undo", "nothing to undo")
	default:
		return opts.scheme().Info("undo", fmt.Sprintf("reverted %s", path))
	}
}

type tokens struct{}

func (t tokens) name() string { return "tokens" }
func (t tokens) desc() string { return "Show token usage stats" }
func (t tokens) args() string { return "" }
func (t tokens) group() string { return grpSession }
func (t tokens) do(opts cmdOpts) string {
	a, scheme := opts.a, opts.scheme()
	var b strings.Builder
	b.WriteString(scheme.Info("input   ", fmt.Sprintf("%d tokens", a.TotalInput)) + "\n")
	b.WriteString(scheme.Info("output  ", fmt.Sprintf("%d tokens", a.TotalOutput)) + "\n")
	b.WriteString(scheme.Info("total   ", fmt.Sprintf("%d tokens", a.TotalInput+a.TotalOutput)) + "\n")
	b.WriteString(scheme.Info("messages", fmt.Sprintf("%d", a.HistoryLen())))
	return b.String()
}

type compact struct{}

func (c compact) name() string { return "compact" }
func (c compact) desc() string { return "Compress history to free context" }
func (c compact) args() string { return "" }
func (c compact) group() string { return grpSession }
func (c compact) do(opts cmdOpts) string {
	oldTokens, newTokens := opts.a.Compact()
	return opts.scheme().Info("compact", fmt.Sprintf("~%d → ~%d tokens", oldTokens, newTokens))
}

type plan struct{}

func (p plan) name() string { return "plan" }
func (p plan) desc() string { return "Toggle plan mode (read-only)" }
func (p plan) args() string { return "" }
func (p plan) group() string { return grpSession }
func (p plan) do(opts cmdOpts) string {
	if opts.a.TogglePlanMode() {
		return opts.scheme().Info("plan", "mode on — read-only; call :plan again to exit")
	}
	return opts.scheme().Info("plan", "mode off — full tools restored")
}

type help struct {
	cmds map[string]command
}

func (h help) name() string { return "help" }
func (h help) desc() string { return "Show this help" }
func (h help) args() string { return "" }
func (h help) group() string { return grpGeneral }
func (h help) do(opts cmdOpts) string {
	return h.render(opts.scheme())
}

func (h help) render(scheme ui.Scheme) string {
	groups := make(map[string][]string)
	order := make([]string, 0, len(h.cmds))
	for n, c := range h.cmds {
		if _, ok := groups[c.group]; !ok {
			order = append(order, c.group)
		}
		groups[c.group] = append(groups[c.group], n)
	}
	sort.Slice(order, func(i, j int) bool { return groupOrder(order[i]) < groupOrder(order[j]) })
	var b strings.Builder
	for i, g := range order {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(fmt.Sprintf("%s%s%s%s\n", ui.Bold, scheme.Secondary, g, ui.Reset))
		names := groups[g]
		sort.Strings(names)
		for _, n := range names {
			display := n
			if h.cmds[n].args != "" {
				display = n + " " + h.cmds[n].args
			}
			b.WriteString(fmt.Sprintf("%-14s— %s\n", display, h.cmds[n].desc))
		}
	}
	b.WriteString(fmt.Sprintf("\n%s:\n", scheme.Secondary+"plays"+ui.Reset))
	b.WriteString(fmt.Sprintf("%-14s— %s", ":<name>", "run a play by name (e.g. :review)"))
	return b.String()
}

func groupOrder(g string) int {
	switch g {
	case grpGeneral:
		return 0
	case grpSession:
		return 1
	case grpModel:
		return 2
	case grpSandbox:
		return 3
	case grpPlays:
		return 4
	}
	return 99
}
