# koko — Project Overview

**koko** 🦍💻 is a security- and privacy-first, sandboxed AI coding assistant for the terminal, written in Go (module `github.com/original-flipster69/koko`, Go 1.24.5). It connects to multiple LLM providers and grants the model least-privilege access to your files and shell — nothing leaves your machine unless you use a remote provider.

## Architecture

```
cmd/koko/            main entrypoint (flag parsing, wiring)
internal/
  cli/               interactive REPL (bubbletea TUI), slash commands (:model, :plan, :vision, :cage, ...)
  provider/          LLM backends: Claude (Anthropic API), Mistral (API-compatible), Ollama (local)
                     + retry, streaming guard, token accounting, prompt caching
  pushpuppet/        the agent loop: tool definitions, session/history management, tool-call execution
  sandbox/           core security boundary: dir allowlist, symlink-safe path resolution, O_NOFOLLOW,
                     .git always denied, typed ValidPath token enforced at compile time
  editor/            file read/write/replace/rename/delete operations behind sandbox validation
  policy/            regex-based exec allow/deny policy for shell commands
  privacy/           secrets + PII redaction (outbound stream and on-disk session writes)
  config/            layered TOML config: defaults < ~/.koko/config.toml < project .koko/config.toml
                     (safe subset only) < env < CLI flags; live :reload
  verify/            verification pipelines/trust checks
  cage/              generates low-privilege user provisioning scripts (:cage)
  plays/             markdown playbooks in ~/.koko/plays/ invoked as :<name>
  ignore/            gitignore-style ignore rules
  diff/, ui/, terminal/, style/, project/   rendering, theming, project detection, misc
```

## Key Security Properties

- **Sandbox** — directory allowlist (default: CWD), symlink-canonicalized paths, `O_NOFOLLOW` on final-component opens (TOCTOU-safe), `.git` unconditionally denied, deny globs for `.env`, keys, credentials, 1 MB file-size cap. The compiler enforces "no raw paths in the editor" via a typed `ValidPath`.
- **Command policy** — deny-by-default regex list (sudo, ssh, eval, `curl|sh`, ...), optional allowlist, mandatory user confirmation per `exec_command`, plus `ulimit` hardening (CPU/memory/output bounds).
- **Privacy** — automatic redaction of API keys/tokens, PII (emails, SSNs, Luhn-verified cards, public IPs) on the outbound LLM stream and session files; startup warning when a remote provider is active.
- **Audit log** — every tool call appended to `~/.koko/audit.jsonl` as a SHA-256 hash-chained JSONL, verified at startup.
- **Elevated-privilege guard** — refuses (with explicit opt-in) to run as root.

## Agent Tools (9)

`read_file`, `write_file`, `replace_in_file`, `rename_file`, `delete_file` (with `/undo`), `list_dir`, `search_files`, `exec_command` (policy-gated + confirmation), `exit_plan_mode`.

## Build & Install

- Build from source: `./build.sh` (produces `./koko`, regenerates `docs/deps.svg`)
- Install: `curl -fsSL https://raw.githubusercontent.com/original-flipster69/koko/main/install.sh | sh` (or `install.cmd` on Windows; mirrors: Codeberg default, GitHub optional; SHA-256 verified)
- Releases via GoReleaser (`.goreleaser.yaml`), CI in `.github/workflows/` and `.forgejo/workflows/`
- API keys via env: `CLAUDE_API_KEY`, `MISTRAL_API_KEY`; Ollama needs none

## Runtime Data (`~/.koko/`)

`config.toml`, `audit.jsonl`, `koko.log`, `session.json`, `STYLE.md` (persistent instructions injected into the system prompt), `plays/`.
