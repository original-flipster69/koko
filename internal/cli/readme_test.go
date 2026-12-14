package cli

import (
	"os"
	"regexp"
	"testing"
)

func TestReadmeCoversCommands(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("reading README: %v", err)
	}
	doc := string(readme)

	defs := append(commandList(nil, nil, nil, "", "", "", Flags{}, nil), help{})
	for _, d := range defs {
		name := ":" + d.name()
		if !regexp.MustCompile(regexp.QuoteMeta(name) + `\b`).MatchString(doc) {
			t.Errorf("command %q is not documented in README.md", name)
		}
	}
}

func TestReadmeNoStaleCommands(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("reading README: %v", err)
	}

	known := map[string]bool{":help": true, ":<play>": true, ":<name>": true, ":review": true}
	for _, d := range commandList(nil, nil, nil, "", "", "", Flags{}, nil) {
		known[":"+d.name()] = true
	}

	rowRe := regexp.MustCompile("(?m)^\\| `(:[a-z]+)")
	for _, m := range rowRe.FindAllStringSubmatch(string(readme), -1) {
		if !known[m[1]] {
			t.Errorf("README documents %q which is not a registered command", m[1])
		}
	}
}
