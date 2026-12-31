package sandbox

import "context"

type execContext struct {
	Ctx context.Context
	// Env is the environment the command runs with. When nil, a minimal
	// hardened environment (no inherited variables) is used.
	Env []string
}

func NewExecContext(ctx context.Context) execContext {
	return execContext{Ctx: ctx, Env: MinimalEnv()}
}

// MinimalEnv returns the stripped-down environment used for sandboxed command
// execution: just enough for the shell and tooling to work, with no secrets
// or user configuration inherited from the parent process.
func MinimalEnv() []string {
	return []string{
		"PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin",
		"HOME=/tmp",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"TMPDIR=/tmp",
		"TERM=dumb",
	}
}
