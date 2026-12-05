// Package hasher computes deterministic content hashes for tasks.
//
// A task hash covers everything that can influence its result: the command,
// declared environment variables, the content of matched input files, shared
// global inputs and the hashes of every upstream task. Any change to those
// produces a new hash and therefore a cache miss.
package hasher

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// Version is mixed into every hash; bump it when the hashing scheme changes.
const Version = "polyrep-hash-v1"

// DefaultIgnores are never treated as task inputs.
var DefaultIgnores = []string{
	"**/.git/**",
	"**/.polyrep/**",
	"**/node_modules/**",
	"**/__pycache__/**",
}

// Input is the canonical description of a task for hashing purposes.
type Input struct {
	Project  string // project directory, slash-separated
	Task     string // task name
	Command  string
	Env      map[string]string // name -> value; absent vars are omitted by the caller
	EnvNames []string          // every declared env var, so "unset" differs from "empty"
	Files    map[string]string // project-relative path -> content hash
	Global   map[string]string // workspace-relative path -> content hash
	Upstream map[string]string // task ID -> task hash
}

// Compute returns the hex-encoded SHA-256 of in. Map iteration order never
// affects the result.
func Compute(in Input) string {
	h := sha256.New()
	field(h, "version", Version)
	field(h, "project", in.Project)
	field(h, "task", in.Task)
	field(h, "command", in.Command)

	names := append([]string(nil), in.EnvNames...)
	for k := range in.Env {
		names = append(names, k)
	}
	for _, k := range dedupeSorted(names) {
		if v, ok := in.Env[k]; ok {
			field(h, "env", k+"="+v)
		} else {
			field(h, "env-unset", k)
		}
	}
	section(h, "file", in.Files)
	section(h, "global", in.Global)
	section(h, "upstream", in.Upstream)
	return hex.EncodeToString(h.Sum(nil))
}

// field writes a length-prefixed record so that no two distinct inputs can
// produce the same byte stream.
func field(h hash.Hash, kind, value string) {
	_, _ = fmt.Fprintf(h, "%s %d:%s\n", kind, len(value), value)
}

func section(h hash.Hash, kind string, m map[string]string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		field(h, kind, k+"\x00"+m[k])
	}
}

// HashFiles hashes every regular file in fsys matched by include and not
// matched by exclude or DefaultIgnores. Keys are slash-separated paths.
// An empty include list matches every file.
func HashFiles(fsys fs.FS, include, exclude []string) (map[string]string, error) {
	if len(include) == 0 {
		include = []string{"**/*"}
	}
	exclude = append(append([]string(nil), exclude...), DefaultIgnores...)
	out := map[string]string{}
	for _, pattern := range include {
		matches, err := doublestar.Glob(fsys, pattern, doublestar.WithFilesOnly(), doublestar.WithNoFollow())
		if err != nil {
			return nil, fmt.Errorf("input glob %q: %w", pattern, err)
		}
		for _, m := range matches {
			if _, done := out[m]; done || matchesAny(exclude, m) {
				continue
			}
			sum, err := hashFile(fsys, m)
			if err != nil {
				return nil, err
			}
			out[m] = sum
		}
	}
	return out, nil
}

// HashPaths hashes the named files relative to dir; missing files are
// recorded as such rather than failing, so optional lockfiles are allowed.
func HashPaths(dir string, paths []string) (map[string]string, error) {
	fsys := os.DirFS(dir)
	out := map[string]string{}
	for _, p := range paths {
		p = path.Clean(strings.TrimPrefix(p, "./"))
		if doublestar.ValidatePattern(p) && strings.ContainsAny(p, "*?[{") {
			m, err := HashFiles(fsys, []string{p}, nil)
			if err != nil {
				return nil, err
			}
			for k, v := range m {
				out[k] = v
			}
			continue
		}
		sum, err := hashFile(fsys, p)
		switch {
		case err == nil:
			out[p] = sum
		case os.IsNotExist(err):
			out[p] = "missing"
		default:
			return nil, err
		}
	}
	return out, nil
}

func hashFile(fsys fs.FS, name string) (string, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash %s: %w", name, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func matchesAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := doublestar.Match(p, name); ok {
			return true
		}
		// "dist/**" should also exclude "dist" itself and anything under it.
		if base, ok := strings.CutSuffix(p, "/**"); ok && (name == base || strings.HasPrefix(name, base+"/")) {
			return true
		}
	}
	return false
}

func dedupeSorted(s []string) []string {
	sort.Strings(s)
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
