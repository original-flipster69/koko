package sandbox

import (
	"context"
	"os/exec"
)

type execContext struct {
	Ctx context.Context
	Env []string
}

func NewExecContext(ctx context.Context) execContext {
	return execContext{Ctx: ctx, Env: minimalEnv()}
}

func strippedCmd(ctx execContext, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx.Ctx, name, args...)
	cmd.Env = ctx.Env
	return cmd
}

func minimalEnv() []string {
	return []string{
		"PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin",
		"HOME=/tmp",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"TMPDIR=/tmp",
		"TERM=dumb",
	}
}
