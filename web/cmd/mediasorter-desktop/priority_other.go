//go:build !windows

package main

import "syscall"

// lowerPriority: the app (and ffmpeg it starts, which inherits it) gives way to whatever the user runs.
// shortcut: on Linux nice is per thread, so only threads started after this inherit it; fine for macOS.
func lowerPriority() {
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10)
}
