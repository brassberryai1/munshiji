//go:build !windows

package main

// Windows ke baahar app ka window browser khud kholta hai, aur uske naap par
// hamara koi control nahi. Yahan kuch karna nahi hai.
func maximizeAppWindow(pid uint32, title string) bool { return false }
