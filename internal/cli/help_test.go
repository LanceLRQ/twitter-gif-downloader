package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestLanguagePriority(t *testing.T) {
	for _, tc := range []struct {
		all, messages, lang string
		want                language
	}{
		{"C", "zh_CN.UTF-8", "zh_CN.UTF-8", english},
		{"", "zh-TW", "en_US.UTF-8", chinese},
		{"", "", "en_US.UTF-8", english},
		{"", "", "zh_CN.UTF-8", chinese},
		{"", "", "fr_FR.UTF-8", english},
	} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.messages)
		t.Setenv("LANGUAGE", "")
		t.Setenv("LANG", tc.lang)
		if got := detectLanguage(); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}

func TestHelpAndMissingArguments(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, lang := range []language{english, chinese} {
		for _, name := range []string{"tgd", "xgd"} {
			c := command{name, lang}
			for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}, {"setup", "--help"}, {"--fps", "12"}, {"--width"}} {
				var out, diag bytes.Buffer
				err := c.run(context.Background(), args, nil, &out, &diag)
				wantError := len(args) > 0 && (args[0] == "--fps" || args[0] == "--width")
				if (err != nil) != wantError {
					t.Fatalf("%s %v: %v", name, args, err)
				}
				help := out.String()
				if wantError {
					help = diag.String()
					if out.Len() != 0 {
						t.Fatal("invalid invocation wrote to stdout")
					}
				}
				for _, section := range []string{lang.text("Usage", "用法"), name + " setup", "-p, --preset", "large (15 fps / 480 px)", "--size", "--max-file-size", lang.text("default 10 MB", "默认 10 MB"), "--try", "--quiet"} {
					if !strings.Contains(help, section) {
						t.Fatalf("%s %v: missing %q in %s", name, args, section, help)
					}
				}
			}
		}
	}
}
