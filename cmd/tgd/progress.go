package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type progress struct {
	out         io.Writer
	live, drawn bool
}

func newProgress(w io.Writer, quiet bool) *progress {
	if quiet {
		return &progress{out: io.Discard}
	}
	p := &progress{out: w}
	if f, ok := w.(*os.File); ok && os.Getenv("TERM") != "dumb" {
		info, err := f.Stat()
		p.live = err == nil && info.Mode()&os.ModeCharDevice != 0
	}
	return p
}

func (p *progress) draw(percent float64, detail string) {
	if !p.live {
		return
	}
	if percent >= 0 {
		percent = min(percent, 100)
		filled := int(percent / 5)
		detail = fmt.Sprintf("[%s%s] %5.1f%%  %s", strings.Repeat("=", filled), strings.Repeat(" ", 20-filled), percent, detail)
	}
	fmt.Fprintf(p.out, "\r  %-64s", detail)
	p.drawn = true
}

func (p *progress) endLine() {
	if p.drawn {
		fmt.Fprintln(p.out)
		p.drawn = false
	}
}

func (p *progress) downloadLine(line string) {
	value, detail, ok := strings.Cut(line, "|")
	if !ok {
		return
	}
	percent, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(value), "%"), 64)
	if err != nil {
		percent = -1
	}
	p.draw(percent, strings.TrimSpace(detail))
}

// Read child output as it arrives. Wait only after the pipe has been drained.
func runLines(cmd *exec.Cmd, visit func(string)) error {
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	lines := bufio.NewScanner(pipe)
	lines.Buffer(make([]byte, 4096), 1<<20)
	for lines.Scan() {
		visit(lines.Text())
	}
	pipe.Close()
	return errors.Join(lines.Err(), cmd.Wait())
}
