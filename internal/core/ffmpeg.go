package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// FindTool mencari ffmpeg/ffprobe: folder "ffmpeg" di samping exe, lalu
// samping exe langsung, lalu PATH.
func FindTool(name string) string {
	exe := name + ".exe"
	if self, err := os.Executable(); err == nil {
		dir := filepath.Dir(self)
		for _, p := range []string{filepath.Join(dir, "ffmpeg", exe), filepath.Join(dir, exe)} {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

func toolCmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, FindTool(name), args...)
	hideWindow(cmd)
	return cmd
}
