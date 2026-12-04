package cli

import (
	"bytes"
	"context"
	"fmt"
	"image/gif"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSizeUnits(t *testing.T) {
	for input, want := range map[string]int64{
		"1": 1, "7b": 7, "1000000": 1000000, "1048576": 1048576,
		"1k": 1024, "1K": 1024, "1kb": 1024, "1KB": 1024, "512kB": 524288,
		"1m": 1048576, "1M": 1048576, "1MB": 1048576, "1mb": 1048576,
		"9223372036854775807": math.MaxInt64,
	} {
		got, err := chinese.parseSize(input)
		if err != nil || got != want {
			t.Errorf("parseSize(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	for _, input := range []string{"", "0", "-1", "+1", "1.5M", "1G", "1gb", "MB", "1 MiB", "9223372036854775808", "9007199254740992KB"} {
		if _, err := chinese.parseSize(input); err == nil {
			t.Errorf("accepted invalid size %q", input)
		}
	}
}

func TestPresetOverrides(t *testing.T) {
	for _, tc := range []struct {
		flags      []string
		fps, width int
	}{
		{nil, 15, 360},
		{[]string{"--preset", "default"}, 15, 360},
		{[]string{"--preset", "small"}, 15, 240},
		{[]string{"--preset", "large"}, 15, 480},
		{[]string{"-p", "small"}, 15, 240},
		{[]string{"--preset", "small", "-p", "large"}, 15, 480},
		{[]string{"--width", "320", "--preset", "large"}, 15, 320},
		{[]string{"--size", "320", "--preset", "large"}, 15, 320},
		{[]string{"-p", "large", "--size", "240", "--fps", "10"}, 10, 240},
	} {
		got, err := chinese.parseOptions(append(tc.flags, "https://example.org/video"))
		if err != nil || got.fps != tc.fps || got.width != tc.width {
			t.Errorf("flags %v: got %+v, %v", tc.flags, got, err)
		}
	}
	for _, args := range [][]string{
		{}, {"file:///video"}, {"https://"}, {"--fps", "9"}, {"--width", "239"}, {"--size", "239"},
		{"--preset", "smooth"}, {"--max-file-size", "1G"}, {"--max-size", "512K"},
	} {
		if len(args) > 0 && strings.HasPrefix(args[0], "--") {
			args = append(args, "https://example.org/video")
		}
		if _, err := chinese.parseOptions(args); err == nil {
			t.Errorf("accepted invalid args %v", args)
		}
	}
}

func TestSizeWarning(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []string
		limit int64
		label string
	}{
		{"default", nil, 10485760, "微信表情建议值"},
		{"custom", []string{"--max-file-size", "1MB"}, 1048576, "自定义提醒值"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := chinese.parseOptions(append(tc.flags, "https://example.org/video"))
			if err != nil {
				t.Fatal(err)
			}
			for _, size := range []int64{tc.limit - 1, tc.limit, tc.limit + 1} {
				var output bytes.Buffer
				opts.warnSize(&output, size)
				if size <= tc.limit {
					if output.Len() != 0 {
						t.Errorf("unexpected warning at %d: %s", size, &output)
					}
					continue
				}
				for _, part := range []string{tc.label, fmt.Sprint(tc.limit), fmt.Sprint(size)} {
					if !strings.Contains(output.String(), part) {
						t.Errorf("missing %q in %q", part, output.String())
					}
				}
			}
		})
	}
}

func TestSavedSize(t *testing.T) {
	for _, tc := range []struct {
		size int64
		want string
	}{
		{999, "999 B"},
		{1024, "1.00 KB"},
		{413750, "404.05 KB"},
		{1048576, "1.00 MB"},
		{1048577, "1.00 MB"},
		{1572864, "1.50 MB"},
	} {
		for _, lang := range []language{english, chinese} {
			want := fmt.Sprintf("%s (%d %s)", tc.want, tc.size, lang.text("bytes", "字节"))
			if got := lang.formatSize(tc.size); got != want {
				t.Errorf("formatSize(%d) = %q, want %q", tc.size, got, want)
			}
		}
	}
}

func TestSetupMissingReportsBoth(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var stdout, stderr bytes.Buffer
	err := (command{"tgd", chinese}).run(context.Background(), []string{"setup"}, nil, &stdout, &stderr)
	if err == nil || !strings.Contains(stderr.String(), "yt-dlp") || !strings.Contains(stderr.String(), "ffmpeg") {
		t.Fatalf("missing dependencies: %v, %s", err, &stderr)
	}
}

func TestLocalVideo(t *testing.T) {
	for _, tool := range []string{"yt-dlp", "ffmpeg"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s unavailable", tool)
		}
	}
	dir := t.TempDir()
	video := filepath.Join(dir, "sample.mp4")
	out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10:duration=1", "-c:v", "mpeg4", video).CombinedOutput()
	if err != nil {
		t.Fatalf("fixture: %v, %s", err, out)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()
	url := server.URL + "/sample.mp4"
	target := filepath.Join(dir, "小猫 v2.1.GIF")
	var stdout, stderr bytes.Buffer
	if err := (command{"tgd", chinese}).run(context.Background(), []string{"--max-file-size", "1", url, target}, nil, &stdout, &stderr); err != nil {
		t.Fatalf("convert: %v, %s", err, &stderr)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if frames.Config.Width != 360 || frames.Config.Height != 203 || len(frames.Image) != 15 {
		t.Fatalf("GIF: %dx%d, %d frames, delays %v", frames.Config.Width, frames.Config.Height, len(frames.Image), frames.Delay)
	}
	saved := "已保存，共 " + chinese.formatSize(int64(len(data)))
	if strings.TrimSpace(stdout.String()) != target || !strings.Contains(stderr.String(), saved) {
		t.Fatalf("stdout=%q stderr=%q", &stdout, &stderr)
	}
	log := stderr.String()
	for _, step := range []string{"default", "15 fps", "360 px", "1 字节", "[1/4]", "[2/4]", "[3/4]", "[4/4]", "已保存"} {
		before, after, ok := strings.Cut(log, step)
		if !ok {
			t.Fatalf("missing or out-of-order %q after %q", step, before)
		}
		log = after
	}
	if strings.Contains(stderr.String(), "\r") {
		t.Fatal("redirected progress contains terminal redraws")
	}
	stdout.Reset()
	stderr.Reset()
	quietTarget := filepath.Join(dir, "quiet.gif")
	if err := (command{"tgd", chinese}).run(context.Background(), []string{"--quiet", "-p", "large", "--size", "320", "--fps", "10", "--max-file-size", "1K", url, quietTarget}, nil, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr.String(), "[1/4]") || !strings.Contains(stderr.String(), "自定义提醒值 "+chinese.formatSize(1024)) || strings.TrimSpace(stdout.String()) != quietTarget {
		t.Fatalf("quiet: stdout=%q stderr=%q", &stdout, &stderr)
	}
	dataOverride, err := os.ReadFile(quietTarget)
	if err != nil {
		t.Fatal(err)
	}
	framesOverride, err := gif.DecodeAll(bytes.NewReader(dataOverride))
	if err != nil {
		t.Fatal(err)
	}
	if framesOverride.Config.Width != 320 || framesOverride.Config.Height != 180 || len(framesOverride.Image) != 10 {
		t.Fatalf("GIF with overrides: %dx%d, %d frames", framesOverride.Config.Width, framesOverride.Config.Height, len(framesOverride.Image))
	}
	if err := (command{"tgd", chinese}).run(context.Background(), []string{url, target}, nil, &stdout, &stderr); err == nil {
		t.Fatal("overwrote existing target")
	}
	after, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("existing GIF changed")
	}
}

func TestLocalMultiVideo(t *testing.T) {
	for _, tool := range []string{"yt-dlp", "ffmpeg"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s unavailable", tool)
		}
	}
	dir := t.TempDir()
	for _, fixture := range []struct{ name, size string }{{"z.mp4", "160x90"}, {"a.mp4", "160x120"}} {
		video := filepath.Join(dir, fixture.name)
		if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i",
			"testsrc2=size="+fixture.size+":rate=10:duration=0.4", "-c:v", "mpeg4", video).CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v, %s", err, out)
		}
	}
	html := []byte(`<!doctype html><video src="/z.mp4"></video><video src="/a.mp4"></video>`)
	if err := os.WriteFile(filepath.Join(dir, "videos.html"), html, 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()
	url := server.URL + "/videos.html"

	for _, tc := range []struct {
		name      string
		flags     []string
		input     string
		wantError string
		sizes     [][2]int
	}{
		{name: "batch", flags: []string{"-p", "small"}, sizes: [][2]int{{240, 135}, {240, 180}}},
		{name: "try", flags: []string{"--try", "--quiet", "-p", "small", "--size", "320", "--fps", "10"}, input: "9\n3\n2", sizes: [][2]int{{480, 270}, {360, 270}}},
		{name: "cancel", flags: []string{"--try"}, input: "q\n", wantError: "已取消选择"},
		{name: "eof", flags: []string{"--try"}, input: "1\n", wantError: "未选择预设", sizes: [][2]int{{240, 135}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
				t.Setenv(key, work)
			}
			target := filepath.Join(dir, tc.name+".gif")
			args := append(tc.flags, url, target)
			var stdout, stderr bytes.Buffer
			err := (command{"tgd", chinese}).run(context.Background(), args, strings.NewReader(tc.input), &stdout, &stderr)
			if tc.wantError == "" && err != nil || tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("convert: %v, %s", err, &stderr)
			}
			var wantPaths strings.Builder
			for i, size := range tc.sizes {
				path := filepath.Join(dir, fmt.Sprintf("%s-%d.gif", tc.name, i+1))
				fmt.Fprintln(&wantPaths, path)
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				config, err := gif.DecodeConfig(bytes.NewReader(data))
				if err != nil || config.Width != size[0] || config.Height != size[1] {
					t.Fatalf("%s: GIF = %+v, %v", path, config, err)
				}
				if tc.name == "try" && !strings.Contains(stderr.String(), chinese.formatSize(int64(len(data)))) {
					t.Fatalf("missing actual size for %s: %s", path, &stderr)
				}
			}
			if got := stdout.String(); got != wantPaths.String() {
				t.Fatalf("paths = %q, want %q", got, wantPaths.String())
			}
			if files, err := filepath.Glob(filepath.Join(dir, tc.name+"*.gif")); err != nil || len(files) != len(tc.sizes) {
				t.Fatalf("unexpected GIFs: %v, %v", files, err)
			}
			if entries, err := os.ReadDir(work); err != nil || len(entries) != 0 {
				t.Fatalf("temporary directory not empty: %v, %v", entries, err)
			}
			if tc.name == "try" {
				log := stderr.String()
				for _, row := range []string{"1. small · 15 fps · 宽 240 px", "2. default · 15 fps · 宽 360 px", "3. large · 15 fps · 宽 480 px"} {
					if strings.Count(log, row) != 2 {
						t.Fatalf("expected %q for both videos: %s", row, log)
					}
				}
				if strings.Contains(log, "[1/4]") || !strings.Contains(log, "选择无效") {
					t.Fatalf("quiet selection: %s", log)
				}
			}
		})
	}
}
