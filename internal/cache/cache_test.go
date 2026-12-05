package cache

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const hash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMissThenHitRestoresOutputs(t *testing.T) {
	store := New(t.TempDir())
	project := t.TempDir()
	writeTree(t, project, map[string]string{
		"dist/app.js":       "console.log(1)",
		"dist/nested/a.css": "body{}",
		"src/index.js":      "source",
	})
	bin := filepath.Join(project, "dist", "run.sh")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	if store.Has(hash) {
		t.Fatal("expected miss on empty store")
	}
	log := []byte("built 3 files\n")
	if err := store.Save(hash, project, []string{"dist/**"}, log, Meta{Task: "web:build", Duration: time.Second}); err != nil {
		t.Fatal(err)
	}
	if !store.Has(hash) {
		t.Fatal("expected hit after save")
	}

	if err := os.RemoveAll(filepath.Join(project, "dist")); err != nil {
		t.Fatal(err)
	}
	gotLog, meta, err := store.Restore(hash, project)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotLog, log) {
		t.Errorf("log = %q", gotLog)
	}
	if meta.Files != 3 || meta.Task != "web:build" {
		t.Errorf("meta = %+v", meta)
	}
	for name, want := range map[string]string{
		"dist/app.js":       "console.log(1)",
		"dist/nested/a.css": "body{}",
		"dist/run.sh":       "#!/bin/sh\necho hi\n",
	} {
		got, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	if fi, _ := os.Stat(bin); fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("executable bit lost: %v", fi.Mode())
	}

	st, err := store.Info()
	if err != nil || st.Entries != 1 || st.Bytes == 0 {
		t.Errorf("info = %+v, %v", st, err)
	}
	if err := store.Clean(); err != nil || store.Has(hash) {
		t.Errorf("clean failed: %v", err)
	}
}

func TestFailedRunsAreNotCached(t *testing.T) {
	store := New(t.TempDir())
	err := store.Save(hash, t.TempDir(), nil, []byte("boom"), Meta{ExitCode: 2})
	if !errors.Is(err, ErrNotCacheable) {
		t.Fatalf("err = %v", err)
	}
	if store.Has(hash) {
		t.Error("failed run must not create an entry")
	}
}

func TestSaveIsIdempotent(t *testing.T) {
	store := New(t.TempDir())
	project := t.TempDir()
	for i := 0; i < 2; i++ {
		if err := store.Save(hash, project, nil, nil, Meta{}); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
}

func TestRestoreRejectsPathTraversal(t *testing.T) {
	for _, name := range []string{"../evil.txt", "/etc/evil", "dist/../../evil"} {
		t.Run(name, func(t *testing.T) {
			store := New(t.TempDir())
			entry := filepath.Join(store.Dir, hash)
			writeTree(t, entry, map[string]string{metaFile: "{}", logFile: ""})
			writeMaliciousArchive(t, filepath.Join(entry, outputsFile), name)

			project := filepath.Join(t.TempDir(), "project")
			_, _, err := store.Restore(hash, project)
			if !errors.Is(err, ErrUnsafePath) {
				t.Fatalf("err = %v, want ErrUnsafePath", err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(project), "evil.txt")); err == nil {
				t.Error("file escaped the project directory")
			}
		})
	}
}

func writeMaliciousArchive(t *testing.T, dst, name string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("pwned")
	_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	if err := os.WriteFile(dst, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
