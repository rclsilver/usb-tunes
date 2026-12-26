package media

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// command runs bin in its own process group, so that cancelling ctx also kills
// the children it spawns (yt-dlp starts deno and ffmpeg).
func command(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}
