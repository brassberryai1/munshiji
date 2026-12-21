//go:build windows

package main

// Windows ka apna MessageBox - koi dependency nahi, sirf user32.dll.

import (
	"syscall"
	"unsafe"
)

var (
	boxUser32      = syscall.NewLazyDLL("user32.dll")
	boxProcMsgBoxW = boxUser32.NewProc("MessageBoxW")
)

func showBoxOS(title, text string) bool {
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return false
	}
	const mbOK = 0x0
	const mbIconError = 0x10
	const mbSetForeground = 0x10000
	boxProcMsgBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbOK|mbIconError|mbSetForeground)
	return true
}

// askBoxOS: haan/na wala box. (jawab, kya box dikha)
func askBoxOS(title, text string) (bool, bool) {
	t, err1 := syscall.UTF16PtrFromString(title)
	m, err2 := syscall.UTF16PtrFromString(text)
	if err1 != nil || err2 != nil {
		return false, false
	}
	const mbYesNo = 0x4
	const mbIconWarning = 0x30
	const mbSetForeground = 0x10000
	r, _, _ := boxProcMsgBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)),
		mbYesNo|mbIconWarning|mbSetForeground)
	return r == 6 /* IDYES */, true
}
