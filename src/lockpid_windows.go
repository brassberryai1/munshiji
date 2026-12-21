//go:build windows

package main

import "syscall"

var (
	procKernel32      = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess   = procKernel32.NewProc("OpenProcess")
	procTerminateProc = procKernel32.NewProc("TerminateProcess")
	procCloseHandle   = procKernel32.NewProc("CloseHandle")
)

const (
	procTerminate      = 0x0001
	procQueryLimited   = 0x1000
)

// pidAlive: kya is pid ka process abhi zinda hai.
func pidAlive(pid int) bool {
	h, _, _ := procOpenProcess.Call(uintptr(procQueryLimited), 0, uintptr(pid))
	if h == 0 {
		return false
	}
	procCloseHandle.Call(h)
	return true
}

// killPid: atki hui copy ko band karna - wahi jo Task Manager karta hai, par
// yahan se, taaki usko dhoondhna na pade.
func killPid(pid int) bool {
	h, _, _ := procOpenProcess.Call(uintptr(procTerminate), 0, uintptr(pid))
	if h == 0 {
		return false
	}
	defer procCloseHandle.Call(h)
	ok, _, _ := procTerminateProc.Call(h, 1)
	return ok != 0
}
