package pushpuppet

import (
	"context"

	"github.com/original-flipster69/koko/internal/provider"
)

type tool struct {
	Name        string
	Description string
	Params      provider.Schema
	Verb        string
	ReadOnly    bool
	AutoVerify  bool
	Quiet       bool
	Gated       func(*PushPuppet) bool
	Handler     func(*PushPuppet, context.Context, provider.ToolCall) string
}

func ptr[T any](v T) *T {
	return &v
}

var tools = []tool{
	{
		Name:        "read_file",
		Description: "Read the contents of a file. Returns numbered lines. Use offset and limit to read specific sections of large files.",
		Verb:        "◇ reading",
		ReadOnly:    true,
		Quiet:       true,
		Handler:     (*PushPuppet).readFile,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"path":   provider.StringParam("Path to the file to read"),
				"offset": provider.IntParam("Start line number (1-based, optional)", ptr(1), nil, nil),
				"limit":  provider.IntParam("Number of lines to read (optional, defaults to entire file)", ptr(1), nil, nil),
			},
			Required: []string{"path"},
		},
	},
	{
		Name:        "write_file",
		Description: "Create a NEW file. Refuses to run if the path already exists unless overwrite=true is explicitly passed (reserved for deliberate full rewrites). For ANY modification of existing files, use replace_in_file — never write_file.",
		Verb:        "✎ writing",
		AutoVerify:  true,
		Handler:     (*PushPuppet).writeFile,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"path":      provider.StringParam("Path to the new file"),
				"content":   provider.StringParam("Full content for the new file"),
				"overwrite": provider.BoolParam("Set to `true` ONLY when deliberately replacing an existing file wholesale. Any modification should go through `replace_in_file` instead.", ptr(false)),
			},
			Required: []string{"path", "content"},
		},
	},
	{
		Name:        "replace_in_file",
		Description: "Replace a unique substring in an existing file. You MUST call read_file on this path earlier in the session before calling replace_in_file — the tool will refuse otherwise. If the file changes on disk after your read, you must re-read it. old_text must match byte-for-byte — whitespace, punctuation, capitalization, and line breaks all count. Copy old_text directly from the read_file output. If a short phrase appears multiple times, expand old_text with surrounding context until it is unique.",
		Verb:        "✎ editing",
		AutoVerify:  true,
		Handler:     (*PushPuppet).replaceInFile,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"path":     provider.StringParam("Path to the file"),
				"old_text": provider.StringParam("Text to find and replace (must be unique in the file)"),
				"new_text": provider.StringParam("Replacement text"),
			},
			Required: []string{"path", "old_text", "new_text"},
		},
	},
	{
		Name:        "rename_file",
		Description: "Move or rename a file",
		Verb:        "⇄ moving",
		Handler:     (*PushPuppet).renameFile,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"old_path": provider.StringParam("Current file path"),
				"new_path": provider.StringParam("New file path"),
			},
			Required: []string{"old_path", "new_path"},
		},
	},
	{
		Name:        "delete_file",
		Description: "Delete a file. Supports undo via /undo.",
		Verb:        "✕ deleting",
		Handler:     (*PushPuppet).deleteFile,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"path": provider.StringParam("Path to the file to delete"),
			},
			Required: []string{"path"},
		},
	},
	{
		Name:        "list_dir",
		Description: "List the contents of a directory. Use recursive=true for a tree view.",
		Verb:        "≡ listing",
		ReadOnly:    true,
		Handler:     (*PushPuppet).listDir,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"path":      provider.StringParam("Path to the directory"),
				"recursive": provider.BoolParam("Set to `true` for recursive tree view", nil),
				"depth":     provider.IntParam("Max depth for recursive listing (1-10, default 3)", ptr(1), ptr(10), ptr(3)),
			},
			Required: []string{"path"},
		},
	},
	{
		Name:        "search_files",
		Description: "Search for a text pattern in files recursively. Returns matches with surrounding context lines. Use glob to filter by file type.",
		Verb:        "⌕ searching",
		ReadOnly:    true,
		Quiet:       true,
		Handler:     (*PushPuppet).searchFiles,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"pattern":       provider.StringParam("Text pattern to search for"),
				"path":          provider.StringParam("Directory to search in (defaults to sandbox root)"),
				"context_lines": provider.IntParam("Number of context lines before/after each match", ptr(0), ptr(10), ptr(2)),
				"glob":          provider.StringParam("File name glob filter (e.g. \"*.go\", \"*.ts\", \"Makefile\")"),
			},
			Required: []string{"pattern"},
		},
	},
	{
		Name:        "exec_command",
		Description: "Execute a shell command and return its output. Runs in the sandbox root directory with a stripped environment. Requires user approval. Only available when sandbox.exec.opt_in = true.",
		Verb:        "⚡ running",
		Quiet:       true,
		Gated:       func(p *PushPuppet) bool { return p.execOptIn },
		Handler:     (*PushPuppet).execCmd,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"command": provider.StringParam("The shell command to execute"),
			},
			Required: []string{"command"},
		},
	},
	{
		Name:        "http_request",
		Description: "Perform an HTTPS request (GET, POST, PUT, PATCH, DELETE, HEAD) to an external host and return status, headers, and a bounded body. Hosts must pass the tools.http allow/deny policy; IP addresses and local hosts are never contacted; new hosts require user approval. Disabled entirely when tools.http.enabled = false.",
		Verb:        "⌁ requesting",
		Gated:       func(p *PushPuppet) bool { return p.httpTool != nil && p.httpTool.Enabled() },
		Handler:     (*PushPuppet).httpRequest,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"method":  provider.StringParam("HTTP method: GET, POST, PUT, PATCH, DELETE, or HEAD"),
				"url":     provider.StringParam("Full https:// URL to request"),
				"body":    provider.StringParam("Optional request body (for POST/PUT/PATCH)"),
				"headers": provider.StringParam("Optional extra headers as a JSON object, e.g. {\"Accept\": \"application/json\"}"),
			},
			Required: []string{"method", "url"},
		},
	},
	{
		Name:        "git_status",
		Description: "Show the git working tree status (current branch, staged/modified/untracked files) of the sandbox repo.",
		Verb:        "⑂ git",
		ReadOnly:    true,
		Quiet:       true,
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() },
		Handler:     (*PushPuppet).gitStatus,
		Params: provider.Schema{
			Type:       "object",
			Properties: map[string]provider.Property{},
		},
	},
	{
		Name:        "git_add",
		Description: "Stage files in the sandbox repo. Pass a specific file path, or empty/\".\" to stage all changes. Globs and flags are rejected.",
		Verb:        "⑂ staging",
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() },
		Handler:     (*PushPuppet).gitAdd,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"path": provider.StringParam("File path to stage, or empty/\".\" for all changes"),
			},
		},
	},
	{
		Name:        "git_commit",
		Description: "Commit staged changes in the sandbox repo. Uses tools.git.user_name/user_email as the author when configured.",
		Verb:        "⑂ committing",
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() },
		Handler:     (*PushPuppet).gitCommit,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"message": provider.StringParam("Commit message"),
			},
			Required: []string{"message"},
		},
	},
	{
		Name:        "git_push",
		Description: "Push a branch to a remote (default \"origin\"). Only available when tools.git.allowed_push = true. Branches in tools.git.branch.deny (default main/master) are always blocked.",
		Verb:        "⑂ pushing",
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() && p.gitTool.AllowedPush() },
		Handler:     (*PushPuppet).gitPush,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"remote": provider.StringParam("Remote name (default \"origin\")"),
				"branch": provider.StringParam("Branch to push (default: current branch)"),
			},
		},
	},
	{
		Name:        "git_pull",
		Description: "Pull (fast-forward) from a remote (default \"origin\"). Only available when tools.git.allowed_pull = true. Diverged histories are never auto-merged.",
		Verb:        "⑂ pulling",
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() && p.gitTool.AllowedPull() },
		Handler:     (*PushPuppet).gitPull,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"remote": provider.StringParam("Remote name (default \"origin\")"),
			},
		},
	},
	{
		Name:        "git_diff",
		Description: "Show a unified diff of the sandbox repo (working tree vs HEAD, or staged with staged=true), optionally limited to one path. Only available when tools.git.allowed_diff = true.",
		Verb:        "⑂ diffing",
		ReadOnly:    true,
		Quiet:       true,
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() && p.gitTool.AllowedDiff() },
		Handler:     (*PushPuppet).gitDiff,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"path":   provider.StringParam("Limit diff to this file path (optional)"),
				"staged": provider.BoolParam("Show staged changes (HEAD vs index) instead of unstaged", ptr(false)),
			},
		},
	},
	{
		Name:        "git_log",
		Description: "Show recent commit log of the sandbox repo. Only available when tools.git.allowed_log = true.",
		Verb:        "⑂ logging",
		ReadOnly:    true,
		Quiet:       true,
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() && p.gitTool.AllowedLog() },
		Handler:     (*PushPuppet).gitLog,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"limit": provider.StringParam("Max entries (default 100, capped)"),
			},
		},
	},
	{
		Name:        "git_branch",
		Description: "Create or switch branches in the sandbox repo. Only available when tools.git.allowed_new_branch and/or tools.git.allowed_switch_branch permit the action.",
		Verb:        "⑂ branch",
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() && p.gitTool.AllowedBranch() },
		Handler:     (*PushPuppet).gitBranch,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"action": provider.StringParam("\"create\" or \"switch\""),
				"name":   provider.StringParam("Branch name"),
			},
			Required: []string{"action", "name"},
		},
	},
	{
		Name:        "git_config",
		Description: "Set local git config user.name or user.email in the sandbox repo. Only available when tools.git.allowed_edit_config = true.",
		Verb:        "⑂ config",
		Gated:       func(p *PushPuppet) bool { return p.gitTool != nil && p.gitTool.Enabled() && p.gitTool.AllowedEditConfig() },
		Handler:     (*PushPuppet).gitConfig,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"key":   provider.StringParam("user.name or user.email"),
				"value": provider.StringParam("The value to set"),
			},
			Required: []string{"key", "value"},
		},
	},
	{
		Name:        "verify",
		Description: "Run the project's verification pipeline (build, lint, tests, etc. as configured) and return the structured result. Use this to check your work — prefer it over running build/test/vet/lint commands yourself via exec_command. Takes no arguments. Note: koko already runs the fast checks automatically after every edit; call this when you want the full pipeline (including slower stages such as tests).",
		Verb:        "✓ verifying",
		Handler:     (*PushPuppet).verifyCmd,
		Params: provider.Schema{
			Type:       "object",
			Properties: map[string]provider.Property{},
		},
	},
	{
		Name:        "exit_plan_mode",
		Description: "Present a plan to the user for approval and exit plan mode. Only callable while plan mode is active. Call this once investigation is done and you have a concrete plan to propose.",
		ReadOnly:    true,
		Handler:     (*PushPuppet).exitPlanMode,
		Params: provider.Schema{
			Type: "object",
			Properties: map[string]provider.Property{
				"plan": provider.StringParam("The plan as markdown — steps, files to change, high-level approach."),
			},
			Required: []string{"plan"},
		},
	},
}

var toolsByName = func() map[string]*tool {
	m := make(map[string]*tool, len(tools))
	for i := range tools {
		m[tools[i].Name] = &tools[i]
	}
	return m
}()

func toolVerb(name string) string {
	if t, ok := toolsByName[name]; ok && t.Verb != "" {
		return t.Verb
	}
	return "working"
}

func toolReadOnly(name string) bool {
	t, ok := toolsByName[name]
	return ok && t.ReadOnly
}

func toolAutoVerify(name string) bool {
	t, ok := toolsByName[name]
	return ok && t.AutoVerify
}

func toolQuiet(name string) bool {
	t, ok := toolsByName[name]
	return ok && t.Quiet
}

func (p *PushPuppet) buildTools() []provider.ToolDef {
	out := make([]provider.ToolDef, 0, len(tools))
	for _, t := range tools {
		if t.Name == "verify" && p.verifier == nil {
			continue
		}
		if t.Gated != nil && !t.Gated(p) {
			continue
		}
		out = append(out, provider.ToolDef{
			Name:        t.Name,
			Description: t.Description,
			Params:      t.Params,
		})
	}
	return out
}

var toolSymbols = map[string]string{
	"read_file":       "ℹ︎",
	"write_file":      "✎",
	"replace_in_file": "✐",
	"delete_file":     "☠︎",
	"rename_file":     "⇄",
	"list_dir":        "≡",
	"search_files":    "⌕",
	"exec_command":    "⚡",
	"http_request":    "⌁",
	"git_status":      "⑂",
	"git_add":         "⑂",
	"git_commit":      "⑂",
	"git_push":        "⑂",
	"git_pull":        "⑂",
	"git_diff":        "⑂",
	"git_log":         "⑂",
	"git_branch":      "⑂",
	"git_config":      "⑂",
	"verify":          "✔",
}
