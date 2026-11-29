package main

import "golang.org/x/sys/windows"

// lowerPriority: the app (and ffmpeg it starts, which inherits the class) gives way to whatever the user runs.
func lowerPriority() {
	_ = windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
}
