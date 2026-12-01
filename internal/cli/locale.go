package cli

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

type language int

const (
	english language = iota
	chinese
)

func (l language) text(en, zh string) string {
	if l == chinese {
		return zh
	}
	return en
}

func detectLanguage() language {
	var value string
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		value = strings.TrimSpace(os.Getenv(key))
		if value != "" {
			break
		}
	}
	if value == "" {
		var out []byte
		switch runtime.GOOS {
		case "darwin":
			out, _ = exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
		case "windows":
			out, _ = exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "(Get-UICulture).Name").Output()
		}
		value = strings.TrimSpace(string(out))
	}
	if strings.HasPrefix(strings.ToLower(value), "zh") {
		return chinese
	}
	return english
}

type command struct {
	name string
	language
}

func (c command) help() string {
	tpl := c.text(`Download a video and convert it to a GIF.

Usage:
  tgd [options] URL [filename]
  tgd setup             Check yt-dlp and FFmpeg and show how to install missing tools
  tgd help              Show this help

Options:
  -p, --preset NAME     small (15 fps / 240 px), default (15 fps / 360 px), large (15 fps / 480 px)
  --fps N               Override the frame rate (minimum 10 fps)
  --size N, --width N   Override the width (minimum 240 px) and preserve the aspect ratio
  --max-file-size SIZE  Warn above this file size (default 1 MB). Use bytes, B, K/KB or M/MB.
                        Units are case-insensitive and use 1024, e.g. 512k, 1MB or 1048576.
  --quiet               Hide settings and progress. Errors and size warnings still appear.
  -h, --help            Show this help

With no filename, the GIF uses the downloaded video's name. Existing files are kept.
`, `从视频链接下载视频并转成 GIF。

用法：
  tgd [选项] URL [文件名]
  tgd setup             检查 yt-dlp 和 FFmpeg，列出缺失工具的安装方式
  tgd help              查看帮助

选项：
  -p, --preset NAME     small (15 fps / 240 px)、default (15 fps / 360 px)、large (15 fps / 480 px)
  --fps N               覆盖预设帧率，最低 10 fps
  --size N, --width N   覆盖预设宽度，最低 240 px，高度等比缩放
  --max-file-size SIZE  文件超过此大小时提醒，默认 1 MB。纯数字按字节，支持 B、K/KB、M/MB，
                        大小写均可，按 1024 进位。例如 512k、1MB、1048576。
  --quiet               隐藏参数和进度，保留错误和大小提醒
  -h, --help            查看帮助

省略文件名时沿用下载文件名，扩展名改为 .gif。同名文件会保留。
`)
	return strings.ReplaceAll(tpl, "tgd", c.name)
}
