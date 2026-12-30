package cli

import (
	"strings"
	"testing"

	"github.com/original-flipster69/koko/internal/ui"
)

func TestEveryCommandHasGroup(t *testing.T) {
	for _, d := range append(commandList(nil, nil, nil, "", "", "", Flags{}, nil), help{}) {
		if d.group() == "" {
			t.Errorf("command :%s has no group", d.name())
		}
		if d.group() != grpGeneral && d.group() != grpSession && d.group() != grpModel && d.group() != grpSandbox && d.group() != grpPlays {
			t.Errorf("command :%s has unknown group %q", d.name(), d.group())
		}
	}
}

func TestHelpGroupsCommands(t *testing.T) {
	cmds := make(map[string]command)
	register(cmds, commandList(nil, nil, nil, "", "", "", Flags{}, nil)...)
	register(cmds, help{cmds})

	out := help{cmds}.render(ui.DefaultScheme())

	for _, want := range []string{grpGeneral, grpSession, grpModel, grpSandbox, grpPlays, ":<name>"} {
		if !strings.Contains(out, want) {
			t.Errorf("help output missing %q", want)
		}
	}
	for n := range cmds {
		if !strings.Contains(out, n) {
			t.Errorf("help output missing command %q", n)
		}
	}

	idx := func(s string) int { return strings.Index(out, s) }
	if idx(grpGeneral) > idx(grpSession) || idx(grpSession) > idx(grpModel) || idx(grpModel) > idx(grpSandbox) || idx(grpSandbox) > idx(grpPlays) {
		t.Error("help sections are not in the declared group order")
	}
	if idx(":clear") < idx(grpSession) || idx(":clear") > idx(grpModel) {
		t.Error(":clear should be listed under the Session section")
	}
	if idx(":run") < idx(grpSandbox) || idx(":run") > idx(grpPlays) {
		t.Error(":run should be listed under the Sandbox & files section")
	}
	if idx(":plays") < idx(grpPlays) {
		t.Error(":plays should be listed under the Plays section")
	}
	if !strings.Contains(out, ":help") {
		t.Error("help output missing :help itself")
	}
	if idx(":help") > idx(grpSession) {
		t.Error(":help should be listed under the General section")
	}
}
