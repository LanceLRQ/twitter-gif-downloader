package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
)

func (l language) checkTools(ctx context.Context, stdout, stderr io.Writer) error {
	ready := true
	for _, tool := range []struct{ name, versionFlag, installURL string }{
		{"yt-dlp", "--version", "https://github.com/yt-dlp/yt-dlp/wiki/Installation"},
		{"ffmpeg", "-version", "https://ffmpeg.org/download.html"},
	} {
		path, err := exec.LookPath(tool.name)
		if err != nil {
			fmt.Fprintf(stderr, l.text("Missing %s. Install it with: %s\n", "缺少 %s。安装方式：%s\n"), tool.name, installHint(tool.name, tool.installURL))
			ready = false
			continue
		}
		output, err := exec.CommandContext(ctx, path, tool.versionFlag).CombinedOutput()
		if err != nil {
			fmt.Fprintf(stderr, l.text("Could not check %s version (%s): %v %s\n", "%s 版本检查失败 (%s)：%v %s\n"), tool.name, path, err, strings.TrimSpace(string(output)))
			ready = false
			continue
		}
		line, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
		fmt.Fprintf(stdout, "%s  %s  %s\n", tool.name, path, strings.TrimSpace(line))
	}
	if !ready {
		return errors.New(l.text("dependency check failed", "依赖检查未通过"))
	}
	return nil
}

func installHint(name, fallback string) string {
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("brew"); err == nil {
			return "brew install " + name
		}
	case "linux":
		if _, err := exec.LookPath("apt-get"); err == nil {
			return "sudo apt-get install " + name
		}
	case "windows":
		if _, err := exec.LookPath("winget"); err == nil {
			id := "yt-dlp.yt-dlp"
			if name == "ffmpeg" {
				id = "Gyan.FFmpeg"
			}
			return "winget install --id " + id + " --exact"
		}
	}
	return fallback
}
