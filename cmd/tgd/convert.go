package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func convert(ctx context.Context, opts options, stderr io.Writer) (string, int64, error) {
	work, err := os.MkdirTemp("", "tgd-*")
	if err != nil {
		return "", 0, fmt.Errorf("创建下载目录失败：%w", err)
	}
	defer os.RemoveAll(work)

	// 输出 JSON 字符串，避免文件名中的引号或换行与路径分隔混淆。
	download := exec.CommandContext(ctx, "yt-dlp", "--ignore-config", "--no-playlist",
		"--playlist-items", "1", "--match-filters", "!playlist_index",
		"--no-simulate", "--paths", "download", "--print", "after_move:%(filepath)j", "--", opts.url)
	download.Dir = work
	download.Stderr = stderr
	output, err := download.Output()
	if err != nil {
		return "", 0, fmt.Errorf("下载失败：%w", err)
	}
	var source string
	if len(output) == 0 {
		return "", 0, errors.New("未下载到单个视频，请提供单个视频链接")
	}
	if err := json.Unmarshal(output, &source); err != nil || source == "" {
		return "", 0, errors.New("下载失败：无法读取 yt-dlp 返回的视频文件路径")
	}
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
	exists := fmt.Errorf("目标文件 %q 已存在，请换一个文件名", name)
	if _, err := os.Lstat(name); err == nil {
		return "", 0, exists
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", 0, fmt.Errorf("检查目标文件失败：%w", err)
	}

	encoded := filepath.Join(work, "result.gif")
	filter := fmt.Sprintf("fps=%d,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen[p];[s1][p]paletteuse", opts.fps, opts.width)
	encode := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-i", source,
		"-map", "0:v:0", "-vf", filter, encoded)
	encode.Stderr = stderr
	if err := encode.Run(); err != nil {
		return "", 0, fmt.Errorf("GIF 转码失败：%w", err)
	}

	file, err := os.Open(encoded)
	if err != nil {
		return "", 0, fmt.Errorf("读取转码结果失败：%w", err)
	}
	defer file.Close()
	// 临时目录与目标目录可能位于不同磁盘。排他创建，保留转码期间出现的同名文件。
	dest, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if errors.Is(err, os.ErrExist) {
		return "", 0, exists
	}
	if err != nil {
		return "", 0, fmt.Errorf("创建目标文件失败：%w", err)
	}
	size, copyErr := io.Copy(dest, file)
	if err := errors.Join(copyErr, dest.Close(), ctx.Err()); err != nil {
		os.Remove(name)
		return "", 0, fmt.Errorf("写入 GIF 失败：%w", err)
	}
	return name, size, nil
}
