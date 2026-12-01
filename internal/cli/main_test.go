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
	for _, custom := range []bool{false, true} {
		for _, size := range []int64{1048575, 1048576, 1048577} {
			var output bytes.Buffer
			opts := options{language: chinese, maxSize: 1048576, customSize: custom}
			opts.warnSize(&output, size)
			if size <= 1048576 {
				if output.Len() != 0 {
					t.Errorf("unexpected warning at %d: %s", size, &output)
				}
				continue
			}
			label := "微信表情建议值"
			if custom {
				label = "自定义提醒值"
			}
			for _, part := range []string{label, "1048576", "1048577"} {
				if !strings.Contains(output.String(), part) {
					t.Errorf("missing %q in %q", part, output.String())
				}
			}
		}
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
	err := (command{"tgd", chinese}).run(context.Background(), []string{"setup"}, &stdout, &stderr)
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
	if err := (command{"tgd", chinese}).run(context.Background(), []string{"--max-file-size", "1", url, target}, &stdout, &stderr); err != nil {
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
	if err := (command{"tgd", chinese}).run(context.Background(), []string{"--quiet", "-p", "large", "--size", "320", "--fps", "10", "--max-file-size", "1K", url, quietTarget}, &stdout, &stderr); err != nil {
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
	if err := (command{"tgd", chinese}).run(context.Background(), []string{url, target}, &stdout, &stderr); err == nil {
		t.Fatal("overwrote existing target")
	}
	after, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("existing GIF changed")
	}
}
