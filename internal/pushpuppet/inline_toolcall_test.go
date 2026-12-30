package pushpuppet

import (
	"testing"
)

func TestParseInlineToolCalls_NumericArgsSurvive(t *testing.T) {
	p := &PushPuppet{}
	content := "{\"tool\":\"read_file\",\"args\":{\"path\":\"internal/provider/messages.go\",\"offset\":22,\"limit\":75}}\n" +
		"some other text\n" +
		"{\"tool\":\"read_file\",\"args\":{\"path\":\"go.mod\"}}"
	calls := p.parseInlineToolCalls(content)
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d: %+v", len(calls), calls)
	}
	if calls[0].Name != "read_file" || calls[0].Args["path"] != "internal/provider/messages.go" {
		t.Errorf("first call wrong: %+v", calls[0])
	}
	if calls[0].Args["offset"] != "22" || calls[0].Args["limit"] != "75" {
		t.Errorf("numeric args lost: %+v", calls[0].Args)
	}
	if calls[1].Args["path"] != "go.mod" {
		t.Errorf("second call wrong: %+v", calls[1])
	}
}

func TestParseInlineToolCalls_GarbageLinesSkipped(t *testing.T) {
	p := &PushPuppet{}
	calls := p.parseInlineToolCalls("{\"tool\":\"\",\"args\":{}}\n{\"nope\":1}\nnot json")
	if len(calls) != 0 {
		t.Errorf("expected 0 calls, got %+v", calls)
	}
}
