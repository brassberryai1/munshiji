//go:build !windows

package main

import "syscall"

// pidAlive: signal 0 se poochh lo.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

func killPid(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, syscall.SIGKILL) == nil
}
