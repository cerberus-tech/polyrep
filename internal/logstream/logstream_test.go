package logstream

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentWritersNeverInterleave(t *testing.T) {
	var buf bytes.Buffer
	out := New(&buf, false)

	const writers, lines = 16, 200
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			lw := out.Writer("p", fmt.Sprintf("w%02d", w))
			for i := 0; i < lines; i++ {
				// Split each line across several writes to exercise buffering.
				msg := fmt.Sprintf("writer=%02d line=%03d payload=%s\n", w, i, strings.Repeat("x", 40))
				for len(msg) > 0 {
					n := min(7, len(msg))
					_, _ = lw.Write([]byte(msg[:n]))
					msg = msg[n:]
				}
			}
			_ = lw.Close()
		}(w)
	}
	wg.Wait()

	got := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(got) != writers*lines {
		t.Fatalf("got %d lines, want %d", len(got), writers*lines)
	}
	for _, l := range got {
		var pw, w, i int
		var payload string
		if _, err := fmt.Sscanf(l, "[w%02d] writer=%02d line=%03d payload=%s", &pw, &w, &i, &payload); err != nil || pw != w || len(payload) != 40 {
			t.Fatalf("corrupted line %q (err=%v)", l, err)
		}
	}
}

func TestPartialLineFlushedOnClose(t *testing.T) {
	var buf bytes.Buffer
	out := New(&buf, false)
	lw := out.Writer("api", "api:build")
	_, _ = lw.Write([]byte("first\nsecond without newline"))
	if strings.Contains(buf.String(), "second") {
		t.Fatal("partial line must not be emitted before Close")
	}
	_ = lw.Close()
	want := "[api:build] first\n[api:build] second without newline\n"
	if buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
	if string(lw.Captured()) != "first\nsecond without newline" {
		t.Errorf("captured = %q", lw.Captured())
	}
}

func TestPrefixPaddingAndColor(t *testing.T) {
	var buf bytes.Buffer
	out := New(&buf, true)
	out.SetPrefixWidth(9)
	lw := out.Writer("web", "web:build")
	_, _ = lw.Write([]byte("ok\r\n"))
	s := buf.String()
	if !strings.HasPrefix(s, "\x1b[") || !strings.HasSuffix(s, " ok\n") {
		t.Errorf("unexpected colored output %q", s)
	}
	a, b := out.Colorize("web", "x"), out.Colorize("web", "x")
	if a != b {
		t.Error("color must be stable per key")
	}
}
