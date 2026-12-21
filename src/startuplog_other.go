//go:build !windows

package main

func showBoxOS(title, text string) bool { return false }

func askBoxOS(title, text string) (bool, bool) { return false, false }
