//go:build unix

package editor

import "syscall"

const noFollowFlag = syscall.O_NOFOLLOW
