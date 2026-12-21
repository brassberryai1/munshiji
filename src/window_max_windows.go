//go:build windows

package main

// window_max_windows.go - Windows par app ki window ko maximise karna.
// Koi naya program install nahi hota: sirf user32.dll ke apne calls.

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	u32                     = syscall.NewLazyDLL("user32.dll")
	procEnumWindows         = u32.NewProc("EnumWindows")
	procGetWindowThreadPid  = u32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible     = u32.NewProc("IsWindowVisible")
	procGetWindowTextW      = u32.NewProc("GetWindowTextW")
	procGetClassNameW       = u32.NewProc("GetClassNameW")
	procShowWindow          = u32.NewProc("ShowWindow")
	procSetForegroundWindow = u32.NewProc("SetForegroundWindow")
)

const swMaximize = 3

func winText(h uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func winClass(h uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func winPid(h uintptr) uint32 {
	var pid uint32
	procGetWindowThreadPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// EnumWindows ka callback ek hi baar banta hai - baar baar banane se Windows
// ke callback slots khatam ho sakte hain.
var (
	enumOnce   sync.Once
	enumCB     uintptr
	enumMu     sync.Mutex
	enumTarget *[]winInfo
)

func visibleWindows() []winInfo {
	enumOnce.Do(func() {
		enumCB = syscall.NewCallback(func(h uintptr, lparam uintptr) uintptr {
			if v, _, _ := procIsWindowVisible.Call(h); v == 0 {
				return 1
			}
			if enumTarget != nil {
				*enumTarget = append(*enumTarget, winInfo{Hwnd: h, Pid: winPid(h), Class: winClass(h), Title: winText(h), Visible: true})
			}
			return 1
		})
	})
	enumMu.Lock()
	out := []winInfo{}
	enumTarget = &out
	procEnumWindows.Call(enumCB, 0)
	enumTarget = nil
	enumMu.Unlock()
	return out
}

// maximizeAppWindow: window banne ka intezaar karo, phir maximise karo.
// Mil jaye to true. Na mile to false - app phir bhi chalti rehti hai.
func maximizeAppWindow(pid uint32, title string) bool {
	deadline := time.Now().Add(12 * time.Second)
	for {
		if w, ok := pickAppWindow(visibleWindows(), pid, title); ok {
			// window banti hai, phir usme page khulta hai - tab maximise.
			time.Sleep(500 * time.Millisecond)
			procShowWindow.Call(w.Hwnd, swMaximize)
			procSetForegroundWindow.Call(w.Hwnd)
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}
