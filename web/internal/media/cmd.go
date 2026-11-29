package media

import (
	"context"
	"os/exec"
	"strconv"
	"sync/atomic"
)

var threads atomic.Int32

// SetThreads: decoder threads for each ffmpeg run (0 = ffmpeg's own choice, all cores).
func SetThreads(n int) { threads.Store(int32(n)) }

// Cmd: ffmpeg or ffprobe without a console window (a GUI app on Windows gets a new one per run otherwise).
func Cmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	if n := threads.Load(); name == FFmpeg && n > 0 { // before -i: applies to the input's decoder
		args = append([]string{"-threads", strconv.Itoa(int(n))}, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	return cmd
}
