package provider

import "testing"

func TestMistralStreamContentFormats(t *testing.T) {
	cases := []struct{ name, sse, want string }{
		{
			"plain strings",
			`data: {"choices":[{"delta":{"content":"Here's a joke"}}]}
data: {"choices":[{"delta":{"content":" for you:"}}]}
data: [DONE]
`,
			"Here's a joke for you:",
		},
		{
			"text parts then string",
			`data: {"choices":[{"delta":{"content":[{"type":"text","text":"Here's"},{"type":"text","text":" a joke"}]}}]}
data: {"choices":[{"delta":{"content":" for you:"}}]}
data: [DONE]
`,
			"Here's a joke for you:",
		},
		{
			"thinking parts omitted",
			`data: {"choices":[{"delta":{"content":[{"type":"thinking","thinking":[{"type":"text","text":"hmm"}]}]}}]}
data: {"choices":[{"delta":{"content":[{"type":"text","text":"Here's a joke"}]}}]}
data: {"choices":[{"delta":{"content":" for you:"}}]}
data: [DONE]
`,
			"Here's a joke for you:",
		},
		{
			"null content",
			`data: {"choices":[{"delta":{"content":null}}]}
data: {"choices":[{"delta":{"content":"Hi"}}]}
data: [DONE]
`,
			"Hi",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := runMistralStream(t, tc.sse)
			if resp.Content != tc.want {
				t.Errorf("content = %q, want %q", resp.Content, tc.want)
			}
		})
	}
}
