// Package cache implements a local content-addressable store for task results.
//
// Each entry lives at <dir>/<hash>/ and contains:
//
//	outputs.tar.gz  files matched by the task's output globs
//	log.txt         captured stdout/stderr
//	meta.json       exit code, duration and creation time
//
// Entries are written to a temporary directory and renamed into place, so a
// reader never observes a partially written entry.
package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	outputsFile = "outputs.tar.gz"
	logFile     = "log.txt"
	metaFile    = "meta.json"
)

var (
	ErrNotCacheable = errors.New("cache: only successful runs are cached")
	ErrUnsafePath   = errors.New("cache: archive entry escapes the project directory")
)

type Meta struct {
	Task      string        `json:"task"`
	ExitCode  int           `json:"exitCode"`
	Duration  time.Duration `json:"durationNs"`
	CreatedAt time.Time     `json:"createdAt"`
	Files     int           `json:"files"`
}

type Store struct {
	Dir string
}

func New(dir string) *Store { return &Store{Dir: dir} }

func (s *Store) entryDir(hash string) string { return filepath.Join(s.Dir, hash) }

// Has reports whether a complete entry exists for hash.
func (s *Store) Has(hash string) bool {
	_, err := os.Stat(filepath.Join(s.entryDir(hash), metaFile))
	return err == nil
}

// Save archives the outputs of a successful run along with its log.
func (s *Store) Save(hash, projectDir string, outputs []string, log []byte, meta Meta) error {
	if meta.ExitCode != 0 {
		return ErrNotCacheable
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.Dir, ".tmp-"+hash[:min(12, len(hash))]+"-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // no-op after a successful rename

	files, err := collectOutputs(projectDir, outputs)
	if err != nil {
		return err
	}
	if err := writeArchive(filepath.Join(tmp, outputsFile), projectDir, files); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, logFile), log, 0o644); err != nil {
		return err
	}
	meta.Files = len(files)
	if meta.CreatedAt.IsZero() {
		meta.CreatedAt = time.Now().UTC()
	}
	mj, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, metaFile), mj, 0o644); err != nil {
		return err
	}

	if err := os.Rename(tmp, s.entryDir(hash)); err != nil {
		if s.Has(hash) {
			return nil // another process stored the same content first
		}
		return err
	}
	return nil
}

// Restore extracts cached outputs into projectDir and returns the saved log.
func (s *Store) Restore(hash, projectDir string) ([]byte, Meta, error) {
	var meta Meta
	dir := s.entryDir(hash)
	mj, err := os.ReadFile(filepath.Join(dir, metaFile))
	if err != nil {
		return nil, meta, err
	}
	if err := json.Unmarshal(mj, &meta); err != nil {
		return nil, meta, fmt.Errorf("cache: corrupt meta for %s: %w", hash, err)
	}
	if err := extractArchive(filepath.Join(dir, outputsFile), projectDir); err != nil {
		return nil, meta, err
	}
	log, err := os.ReadFile(filepath.Join(dir, logFile))
	if err != nil {
		return nil, meta, err
	}
	return log, meta, nil
}

type Stats struct {
	Entries int
	Bytes   int64
}

// Info summarizes the size of the store.
func (s *Store) Info() (Stats, error) {
	var st Stats
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".tmp-") {
			continue
		}
		st.Entries++
		_ = filepath.WalkDir(filepath.Join(s.Dir, e.Name()), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if fi, err := d.Info(); err == nil {
					st.Bytes += fi.Size()
				}
			}
			return nil
		})
	}
	return st, nil
}

// Clean removes every cache entry.
func (s *Store) Clean() error { return os.RemoveAll(s.Dir) }
