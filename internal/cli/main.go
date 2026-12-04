package cli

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

type options struct {
	language
	url, name  string
	preset     string
	quiet, try bool
	fps, width int
	maxSize    int64
	customSize bool
}

const presetFPS = 15

var presets = [...]struct {
	name  string
	width int
}{{"small", 240}, {"default", 360}, {"large", 480}}

// Main runs the CLI under the name of the installed command.
func Main(name string) {
	c := command{name, detectLanguage()}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := c.run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}

func (c command) run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 2 && args[0] == "setup" && (args[1] == "--help" || args[1] == "-h") {
		args = args[1:]
	}
	if len(args) == 0 || (len(args) == 1 && args[0] == "help") {
		_, err := io.WriteString(stdout, c.help())
		return err
	}
	if args[0] == "setup" {
		if len(args) != 1 {
			io.WriteString(stderr, c.help())
			return errors.New(c.text("setup takes no arguments", "setup 不接受其他参数"))
		}
		return c.checkTools(ctx, stdout, stderr)
	}
	opts, err := c.parseOptions(args)
	if errors.Is(err, flag.ErrHelp) {
		_, err = io.WriteString(stdout, c.help())
		return err
	}
	if err != nil {
		io.WriteString(stderr, c.help())
		return err
	}
	p := newProgress(stderr, opts.quiet)
	if !opts.try {
		fmt.Fprintf(p.out, c.text("Preset %s · %d fps · width %d px · size warning at %d bytes\n", "预设 %s · %d fps · 宽 %d px · 提醒值 %d 字节\n"), opts.preset, opts.fps, opts.width, opts.maxSize)
	}
	fmt.Fprintln(p.out, c.text("[1/4] Checking dependencies", "[1/4] 检查依赖"))
	if err := c.checkTools(ctx, io.Discard, stderr); err != nil {
		return err
	}
	return convert(ctx, opts, stdin, stdout, stderr, p)
}

func (l language) parseOptions(args []string) (options, error) {
	opts := options{language: l, maxSize: 10 << 20}
	flags := flag.NewFlagSet("tgd", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.preset, "preset", "default", "")
	flags.StringVar(&opts.preset, "p", "default", "")
	flags.BoolVar(&opts.quiet, "quiet", false, "")
	flags.BoolVar(&opts.try, "try", false, "")
	fps := flags.Int("fps", 0, "")
	width := flags.Int("width", 0, "")
	flags.IntVar(width, "size", 0, "")
	flags.Func("max-file-size", "", func(value string) error {
		var err error
		opts.maxSize, err = l.parseSize(value)
		opts.customSize = true
		return err
	})
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	opts.fps = presetFPS
	for _, preset := range presets {
		if preset.name == opts.preset {
			opts.width = preset.width
			break
		}
	}
	if opts.width == 0 {
		return opts, fmt.Errorf(l.text("unknown preset %q (choose small, default or large)", "未知预设 %q，可用 small、default 或 large"), opts.preset)
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "fps":
			opts.fps = *fps
		case "size", "width":
			opts.width = *width
		}
	})
	if opts.fps < 10 {
		return opts, errors.New(l.text("--fps must be at least 10", "--fps 最低为 10"))
	}
	if opts.width < 240 {
		return opts, errors.New(l.text("--size and --width must be at least 240 px", "--size 和 --width 最低为 240 px"))
	}
	if flags.NArg() < 1 || flags.NArg() > 2 {
		return opts, errors.New(l.text("expected one video URL and an optional filename", "请输入一个视频 URL，后面可跟一个文件名"))
	}
	opts.url = flags.Arg(0)
	u, err := url.Parse(opts.url)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return opts, errors.New(l.text("enter a complete HTTP or HTTPS video URL", "请输入完整的 HTTP 或 HTTPS 视频 URL"))
	}
	if flags.NArg() == 2 {
		opts.name = flags.Arg(1)
		if opts.name == "" {
			return opts, errors.New(l.text("the output filename cannot be empty", "指定的文件名不能为空"))
		}
	}
	return opts, nil
}

func (l language) parseSize(value string) (int64, error) {
	invalid := fmt.Errorf(l.text("invalid size %q: use a positive integer in bytes or B, K/KB, M/MB (base 1024)", "无效大小 %q，请输入正整数字节数或使用 B、K/KB、M/MB (1024 进位)"), value)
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

func (l language) formatSize(size int64) string {
	var display string
	switch {
	case size >= 1<<20:
		display = fmt.Sprintf("%.2f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		display = fmt.Sprintf("%.2f KB", float64(size)/(1<<10))
	default:
		display = fmt.Sprintf("%d B", size)
	}
	return fmt.Sprintf(l.text("%s (%d bytes)", "%s (%d 字节)"), display, size)
}

func (opts options) warnSize(w io.Writer, size int64) {
	if size > opts.maxSize {
		label := opts.text("WeChat sticker guideline", "微信表情建议值")
		if opts.customSize {
			label = opts.text("custom size limit", "自定义提醒值")
		}
		fmt.Fprintf(w, opts.text("Warning: saved GIF is %s, above the %s of %s. Try --preset small or lower --fps or --size and use a new filename.\n", "提醒：GIF 已保存。文件大小为 %s，超过%s %s。可尝试 --preset small，或调低 --fps、--size 后换名重试。\n"), opts.formatSize(size), label, opts.formatSize(opts.maxSize))
	}
}
