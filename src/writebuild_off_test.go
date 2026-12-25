//go:build !write

package main

// writeBuildForTest: tests that need the Tally-writing build skip themselves without it.
const writeBuildForTest = false
