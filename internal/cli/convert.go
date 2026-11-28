package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func convert(ctx context.Context, opts options, stderr io.Writer, p *progress) (string, int64, error) {
	work, err := os.MkdirTemp("", "tgd-*")
	if err != nil {
		return "", 0, fmt.Errorf(opts.text("create temporary directory: %w", "创建下载目录失败：%w"), err)
	}
	defer os.RemoveAll(work)

	fmt.Fprintln(p.out, opts.text("[2/4] Downloading video", "[2/4] 下载视频"))
	args := []string{"--ignore-config", "--no-playlist",
		"--playlist-items", "1", "--match-filters", "!playlist_index",
		"--no-simulate", "--paths", "download", "--print", "after_move:file:%(.{filepath,duration})j"}
	if p.live {
		args = append(args, "--progress", "--newline", "--progress-template", "download:bytes:%(progress._percent_str)s|%(progress.downloaded_bytes)s B  %(progress._speed_str)s")
	}
	download := exec.CommandContext(ctx, "yt-dlp", append(args, "--", opts.url)...)
	download.Dir = work
	download.Stderr = stderr
	var metadata string
	err = runLines(download, func(line string) {
		if value, ok := strings.CutPrefix(line, "file:"); ok {
			metadata = value
		} else if value, ok := strings.CutPrefix(line, "bytes:"); ok {
			p.downloadLine(value)
		}
	})
	p.endLine()
	if err != nil {
		return "", 0, fmt.Errorf(opts.text("download failed: %w", "下载失败：%w"), err)
	}
	if metadata == "" {
		return "", 0, errors.New(opts.text("no video downloaded; provide a single video URL", "未下载到单个视频，请提供单个视频链接"))
	}
	var media struct {
		Filepath string
		Duration float64
	}
	if err := json.Unmarshal([]byte(metadata), &media); err != nil || media.Filepath == "" {
		return "", 0, errors.New(opts.text("could not read the video path from yt-dlp", "下载失败：无法读取 yt-dlp 返回的视频文件路径"))
	}
	source := media.Filepath
	if !filepath.IsAbs(source) {
		source = filepath.Join(work, source)
	}
	name := opts.name
	if name == "" {
		base := filepath.Base(source)
		name = strings.TrimSuffix(base, filepath.Ext(base)) + ".gif"
	} else if !strings.EqualFold(filepath.Ext(name), ".gif") {
		name += ".gif"
	}
	exists := fmt.Errorf(opts.text("output %q already exists; choose a different filename", "目标文件 %q 已存在，请换一个文件名"), name)
	if _, err := os.Lstat(name); err == nil {
		return "", 0, exists
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", 0, fmt.Errorf(opts.text("check output file: %w", "检查目标文件失败：%w"), err)
	}

	encoded := filepath.Join(work, "result.gif")
	filter := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen[p];[s1][p]paletteuse", opts.fps, opts.width)
	fmt.Fprintln(p.out, opts.text("[3/4] Encoding GIF", "[3/4] 转换 GIF"))
	args = []string{"-nostdin", "-v", "error", "-i", source, "-map", "0:v:0", "-vf", filter}
	if p.live {
		args = append(args, "-nostats", "-progress", "pipe:1")
	}
	encode := exec.CommandContext(ctx, "ffmpeg", append(args, encoded)...)
	encode.Stderr = stderr
	if p.live {
		err = runLines(encode, func(line string) {
			if value, ok := strings.CutPrefix(line, "out_time_us="); ok {
				us, err := strconv.ParseInt(value, 10, 64)
				if err == nil && us >= 0 {
					seconds := float64(us) / 1e6
					percent := -1.0
					if media.Duration > 0 {
						percent = 100 * seconds / media.Duration
					}
					p.draw(percent, fmt.Sprintf("%.1f s", seconds))
				}
			}
		})
		if err == nil {
			p.draw(100, "")
		}
		p.endLine()
	} else {
		err = encode.Run()
	}
	if err != nil {
		return "", 0, fmt.Errorf(opts.text("GIF encoding failed: %w", "GIF 转码失败：%w"), err)
	}

	fmt.Fprintf(p.out, opts.text("[4/4] Saving %s\n", "[4/4] 保存 %s\n"), name)
	file, err := os.Open(encoded)
	if err != nil {
		return "", 0, fmt.Errorf(opts.text("read encoded GIF: %w", "读取转码结果失败：%w"), err)
	}
	defer file.Close()
	// 临时目录与目标目录可能位于不同磁盘。排他创建，保留转码期间出现的同名文件。
	dest, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if errors.Is(err, os.ErrExist) {
		return "", 0, exists
	}
	if err != nil {
		return "", 0, fmt.Errorf(opts.text("create output file: %w", "创建目标文件失败：%w"), err)
	}
	size, copyErr := io.Copy(dest, file)
	if err := errors.Join(copyErr, dest.Close(), ctx.Err()); err != nil {
		os.Remove(name)
		return "", 0, fmt.Errorf(opts.text("write GIF: %w", "写入 GIF 失败：%w"), err)
	}
	return name, size, nil
}
