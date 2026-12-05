// Package logstream multiplexes the output of concurrently running tasks onto
// a single writer. Output is buffered per task until a full line is available
// and every line is written atomically with a task prefix, so lines from
// different tasks never interleave.
package logstream

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"sync"
)

var palette = []string{"36", "33", "32", "35", "34", "96", "93", "92", "95", "94"}

const reset = "\x1b[0m"

// Output is a shared, mutex-guarded destination for prefixed lines.
type Output struct {
	mu    sync.Mutex
	w     io.Writer
	color bool
	width int
}

func New(w io.Writer, color bool) *Output { return &Output{w: w, color: color} }

// ColorEnabled reports whether w is a terminal and NO_COLOR is unset.
func ColorEnabled(w io.Writer) bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// SetPrefixWidth pads every prefix to n characters so log columns align.
func (o *Output) SetPrefixWidth(n int) {
	o.mu.Lock()
	o.width = n
	o.mu.Unlock()
}

// Printf writes an unprefixed status line.
func (o *Output) Printf(format string, args ...any) {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, _ = fmt.Fprintf(o.w, format, args...)
}

// Colorize wraps s in the color for key when color output is enabled.
func (o *Output) Colorize(key, s string) string {
	if !o.color {
		return s
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return "\x1b[" + palette[h.Sum32()%uint32(len(palette))] + "m" + s + reset
}

// Dim renders s in a muted style when color output is enabled.
func (o *Output) Dim(s string) string {
	if !o.color {
		return s
	}
	return "\x1b[2m" + s + reset
}

func (o *Output) writeLines(colorKey, prefix string, lines [][]byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	pad := fmt.Sprintf("%-*s", o.width+2, "["+prefix+"]")
	pad = o.Colorize(colorKey, pad)
	for _, l := range lines {
		_, _ = io.WriteString(o.w, pad+" ")
		_, _ = o.w.Write(l)
		_, _ = io.WriteString(o.w, "\n")
	}
}

// Writer returns a line-buffered writer that emits lines tagged with prefix.
// colorKey selects the prefix color, typically the project name.
func (o *Output) Writer(colorKey, prefix string) *LineWriter {
	return &LineWriter{out: o, key: colorKey, prefix: prefix}
}

// LineWriter buffers partial lines and forwards complete ones to an Output.
// Everything written is also captured so it can be stored in the cache.
type LineWriter struct {
	mu      sync.Mutex
	out     *Output
	key     string
	prefix  string
	pending []byte
	capture bytes.Buffer
}

func (lw *LineWriter) Write(p []byte) (int, error) {
	lw.mu.Lock()
	defer lw.mu.Unlock()
	lw.capture.Write(p)
	lw.pending = append(lw.pending, p...)

	var lines [][]byte
	for {
		i := bytes.IndexByte(lw.pending, '\n')
		if i < 0 {
			break
		}
		lines = append(lines, bytes.TrimSuffix(lw.pending[:i], []byte("\r")))
		lw.pending = lw.pending[i+1:]
	}
	if len(lines) > 0 {
		lw.out.writeLines(lw.key, lw.prefix, lines)
		lw.pending = append([]byte(nil), lw.pending...)
	}
	return len(p), nil
}

// Close flushes any trailing partial line.
func (lw *LineWriter) Close() error {
	lw.mu.Lock()
	defer lw.mu.Unlock()
	if len(lw.pending) > 0 {
		lw.out.writeLines(lw.key, lw.prefix, [][]byte{lw.pending})
		lw.pending = nil
	}
	return nil
}

// Captured returns a copy of everything written so far.
func (lw *LineWriter) Captured() []byte {
	lw.mu.Lock()
	defer lw.mu.Unlock()
	return bytes.Clone(lw.capture.Bytes())
}
