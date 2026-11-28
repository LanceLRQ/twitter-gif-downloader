package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
)

const usage = `用法：
  tgd setup
  tgd [选项] URL [文件名]

  --preset NAME    default (10 fps / 240 px)、small (8 / 160)、smooth (15 / 480)
  --fps N          覆盖预设的帧率
  --width N        覆盖预设的宽度，高度等比缩放
  --max-size SIZE  超过此大小时提醒，默认 1 MB。纯数字按字节，支持 B、K/KB、M/MB，
                   大小写均可，按 1024 进位。例如 512k、1MB、1048576。
  --help           显示帮助
  --quiet          隐藏运行参数和进度，保留错误和大小提醒

省略文件名时沿用下载文件名，扩展名改为 .gif。同名文件会保留。
`

type options struct {
	url, name  string
	preset     string
	quiet      bool
	fps, width int
	maxSize    int64
	customSize bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tgd:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "setup" {
		if len(args) != 1 {
			return errors.New("用法：tgd setup")
		}
		return checkTools(ctx, stdout, stderr)
	}
	opts, err := parseOptions(args)
	if errors.Is(err, flag.ErrHelp) {
		_, err = io.WriteString(stdout, usage)
		return err
	}
	if err != nil {
		return err
	}
	p := newProgress(stderr, opts.quiet)
	fmt.Fprintf(p.out, "预设 %s · %d fps · 宽 %d px · 提醒值 %d 字节\n", opts.preset, opts.fps, opts.width, opts.maxSize)
	fmt.Fprintln(p.out, "[1/4] 检查依赖")
	if err := checkTools(ctx, io.Discard, stderr); err != nil {
		return err
	}
	path, size, err := convert(ctx, opts, stderr, p)
	if err != nil {
		return err
	}
	fmt.Fprintf(p.out, "已保存，共 %d 字节\n", size)
	opts.warnSize(stderr, size)
	_, err = fmt.Fprintln(stdout, path)
	return err
}

func parseOptions(args []string) (options, error) {
	opts := options{maxSize: 1 << 20}
	flags := flag.NewFlagSet("tgd", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.preset, "preset", "default", "")
	flags.BoolVar(&opts.quiet, "quiet", false, "")
	fps := flags.Int("fps", 0, "")
	width := flags.Int("width", 0, "")
	flags.Func("max-size", "", func(value string) error {
		var err error
		opts.maxSize, err = parseSize(value)
		opts.customSize = true
		return err
	})
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	switch opts.preset {
	case "default":
		opts.fps, opts.width = 10, 240
	case "small":
		opts.fps, opts.width = 8, 160
	case "smooth":
		opts.fps, opts.width = 15, 480
	default:
		return opts, fmt.Errorf("未知预设 %q，可用 default、small 或 smooth", opts.preset)
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "fps":
			opts.fps = *fps
		case "width":
			opts.width = *width
		}
	})
	if opts.fps <= 0 || opts.width <= 0 {
		return opts, errors.New("--fps 和 --width 需要正整数")
	}
	if flags.NArg() < 1 || flags.NArg() > 2 {
		return opts, errors.New("用法：tgd [选项] URL [文件名]，使用 tgd --help 查看选项")
	}
	opts.url = flags.Arg(0)
	u, err := url.Parse(opts.url)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return opts, errors.New("请输入完整的 HTTP 或 HTTPS 视频 URL")
	}
	if flags.NArg() == 2 {
		opts.name = flags.Arg(1)
		if opts.name == "" {
			return opts, errors.New("指定的文件名不能为空")
		}
	}
	return opts, nil
}

func parseSize(value string) (int64, error) {
	invalid := fmt.Errorf("无效大小 %q，请输入正整数字节数或使用 B、K/KB、M/MB (1024 进位)", value)
	end := 0
	for end < len(value) && value[end] >= '0' && value[end] <= '9' {
		end++
	}
	n, err := strconv.ParseInt(value[:end], 10, 64)
	if err != nil || n == 0 {
		return 0, invalid
	}
	var unit int64
	switch strings.ToUpper(value[end:]) {
	case "", "B":
		unit = 1
	case "K", "KB":
		unit = 1 << 10
	case "M", "MB":
		unit = 1 << 20
	default:
		return 0, invalid
	}
	if n > math.MaxInt64/unit {
		return 0, invalid
	}
	return n * unit, nil
}

func (opts options) warnSize(w io.Writer, size int64) {
	if size > opts.maxSize {
		label := "微信表情建议值"
		if opts.customSize {
			label = "自定义提醒值"
		}
		fmt.Fprintf(w, "提醒：GIF 已保存。文件大小为 %d 字节，超过%s %d 字节。可尝试 --preset small，或调低 --fps、--width 后换名重试。\n", size, label, opts.maxSize)
	}
}
