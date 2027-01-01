package sandbox

import "context"

type execContext struct {
	Ctx context.Context
	Env []string
}

func NewExecContext(ctx context.Context) execContext {
	return execContext{Ctx: ctx, Env: MinimalEnv()}
}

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
