package cli

import (
	"bufio"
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

type downloadedVideo struct {
	Filepath string
	Duration float64
}

func convert(ctx context.Context, opts options, stdin io.Reader, stdout, stderr io.Writer, p *progress) (resultErr error) {
	work, err := os.MkdirTemp("", "tgd-*")
	if err != nil {
		return fmt.Errorf(opts.text("create temporary directory: %w", "创建下载目录失败：%w"), err)
	}
	defer func() {
		if err := os.RemoveAll(work); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf(opts.text("clean temporary directory: %w", "清理临时目录失败：%w"), err))
		}
	}()

	videos, err := downloadVideos(ctx, opts, work, stderr, p)
	if err != nil {
		return err
	}
	names := make([]string, len(videos))
	for i, video := range videos {
		name := opts.name
		if name == "" {
			base := filepath.Base(video.Filepath)
			name = strings.TrimSuffix(base, filepath.Ext(base)) + ".gif"
		} else if !strings.EqualFold(filepath.Ext(name), ".gif") {
			name += ".gif"
		}
		if len(videos) > 1 {
			ext := filepath.Ext(name)
			name = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), i+1, ext)
		}
		if _, err := os.Lstat(name); err == nil {
			return opts.outputExists(name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf(opts.text("check output file: %w", "检查目标文件失败：%w"), err)
		}
		names[i] = name
	}

	var input *bufio.Scanner
	if opts.try {
		input = bufio.NewScanner(stdin)
	}
	for i, video := range videos {
		name := names[i]
		tempBase := filepath.Join(work, fmt.Sprintf("result-%d", i+1))
		encoded := tempBase + ".gif"
		fmt.Fprintln(p.out, opts.text("[3/4] Encoding GIF", "[3/4] 转换 GIF"))
		if opts.try {
			encoded, err = comparePresets(ctx, opts, video, tempBase, name, input, stderr, p)
		} else {
			err = encodeGIF(ctx, opts, video, encoded, stderr, p)
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(p.out, opts.text("[4/4] Saving %s\n", "[4/4] 保存 %s\n"), name)
		size, err := saveGIF(ctx, opts, encoded, name)
		if err != nil {
			return err
		}
		fmt.Fprintf(p.out, opts.text("Saved %s\n", "已保存，共 %s\n"), opts.formatSize(size))
		opts.warnSize(stderr, size)
		if _, err := fmt.Fprintln(stdout, name); err != nil {
			return err
		}
	}
	return nil
}

func downloadVideos(ctx context.Context, opts options, work string, stderr io.Writer, p *progress) ([]downloadedVideo, error) {
	fmt.Fprintln(p.out, opts.text("[2/4] Downloading video", "[2/4] 下载视频"))
	args := []string{"--ignore-config", "--yes-playlist",
		"--no-simulate", "--paths", "download", "--print", "after_move:file:%(.{filepath,duration})j"}
	if p.live {
		args = append(args, "--progress", "--newline", "--progress-template", "download:bytes:%(progress._percent_str)s|%(progress.downloaded_bytes)s B  %(progress._speed_str)s")
	}
	download := exec.CommandContext(ctx, "yt-dlp", append(args, "--", opts.url)...)
	download.Dir = work
	download.Stderr = stderr
	var metadata []string
	err := runLines(download, func(line string) {
		if value, ok := strings.CutPrefix(line, "file:"); ok {
			metadata = append(metadata, value)
			p.endLine()
		} else if value, ok := strings.CutPrefix(line, "bytes:"); ok {
			p.downloadLine(value)
		}
	})
	p.endLine()
	if err != nil {
		return nil, fmt.Errorf(opts.text("download failed: %w", "下载失败：%w"), err)
	}
	if len(metadata) == 0 {
		return nil, errors.New(opts.text("no videos downloaded", "未下载到视频"))
	}
	videos := make([]downloadedVideo, len(metadata))
	for i, value := range metadata {
		video := &videos[i]
		if err := json.Unmarshal([]byte(value), video); err != nil || video.Filepath == "" {
			return nil, errors.New(opts.text("could not read the video path from yt-dlp", "下载失败：无法读取 yt-dlp 返回的视频文件路径"))
		}
		if !filepath.IsAbs(video.Filepath) {
			video.Filepath = filepath.Join(work, video.Filepath)
		}
	}
	return videos, nil
}

func encodeGIF(ctx context.Context, opts options, media downloadedVideo, encoded string, stderr io.Writer, p *progress) error {
	filter := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen[p];[s1][p]paletteuse", opts.fps, opts.width)
	args := []string{"-nostdin", "-v", "error", "-i", media.Filepath, "-map", "0:v:0", "-vf", filter}
	if p.live {
		args = append(args, "-nostats", "-progress", "pipe:1")
	}
	encode := exec.CommandContext(ctx, "ffmpeg", append(args, encoded)...)
	encode.Stderr = stderr
	var err error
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
		return fmt.Errorf(opts.text("GIF encoding failed: %w", "GIF 转码失败：%w"), err)
	}
	return nil
}

func comparePresets(ctx context.Context, opts options, video downloadedVideo, tempBase, name string, input *bufio.Scanner, stderr io.Writer, p *progress) (string, error) {
	var candidates [len(presets)]string
	var sizes [len(presets)]int64
	opts.fps = presetFPS
	for i, preset := range presets {
		path := tempBase + "-" + preset.name + ".gif"
		opts.width = preset.width
		if err := encodeGIF(ctx, opts, video, path, stderr, p); err != nil {
			return "", err
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf(opts.text("read GIF size: %w", "读取 GIF 大小失败：%w"), err)
		}
		candidates[i], sizes[i] = path, info.Size()
	}

	fmt.Fprintf(stderr, opts.text("Choose a preset for %s\n", "为 %s 选择预设\n"), name)
	for i, preset := range presets {
		fmt.Fprintf(stderr, opts.text("  %d. %s · %d fps · width %d px · %s\n", "  %d. %s · %d fps · 宽 %d px · %s\n"),
			i+1, preset.name, presetFPS, preset.width, opts.formatSize(sizes[i]))
	}
	for {
		fmt.Fprintln(stderr, opts.text("Enter 1, 2 or 3 to save, or q to cancel.", "输入 1、2 或 3 保存，输入 q 取消。"))
		// 等待输入时也允许 Ctrl+C 结束程序并清理临时目录。
		scanned := make(chan bool, 1)
		go func() { scanned <- input.Scan() }()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case ok := <-scanned:
			if !ok {
				if err := input.Err(); err != nil {
					return "", fmt.Errorf(opts.text("read preset choice: %w", "读取预设选择失败：%w"), err)
				}
				return "", errors.New(opts.text("no preset selected", "未选择预设"))
			}
		}
		choice := strings.TrimSpace(input.Text())
		if strings.EqualFold(choice, "q") {
			return "", errors.New(opts.text("selection canceled", "已取消选择"))
		}
		if number, err := strconv.Atoi(choice); err == nil && number >= 1 && number <= len(candidates) {
			return candidates[number-1], nil
		}
		fmt.Fprintln(stderr, opts.text("Invalid choice.", "选择无效。"))
	}
}

func saveGIF(ctx context.Context, opts options, encoded, name string) (int64, error) {
	file, err := os.Open(encoded)
	if err != nil {
		return 0, fmt.Errorf(opts.text("read encoded GIF: %w", "读取转码结果失败：%w"), err)
	}
	defer file.Close()
	// 临时目录与目标目录可能位于不同磁盘。排他创建，保留转码期间出现的同名文件。
	dest, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if errors.Is(err, os.ErrExist) {
		return 0, opts.outputExists(name)
	}
	if err != nil {
		return 0, fmt.Errorf(opts.text("create output file: %w", "创建目标文件失败：%w"), err)
	}
	size, copyErr := io.Copy(dest, file)
	if err := errors.Join(copyErr, dest.Close(), ctx.Err()); err != nil {
		os.Remove(name)
		return 0, fmt.Errorf(opts.text("write GIF: %w", "写入 GIF 失败：%w"), err)
	}
	return size, nil
}

func (l language) outputExists(name string) error {
	return fmt.Errorf(l.text("output %q already exists; choose a different filename", "目标文件 %q 已存在，请换一个文件名"), name)
}
