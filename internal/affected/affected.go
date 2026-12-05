// Package affected maps git changes onto the projects that own them and walks
// the reverse dependency graph to find every project that must re-run.
package affected

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/cerberus-tech/polyrep/internal/workspace"
)

// ChangeSource abstracts how changed files are discovered so tests can inject
// a fixed set without touching a real git repository.
type ChangeSource interface {
	ChangedFiles(root, base, head string) ([]string, error)
}

// GitSource uses git merge-base + diff --name-only, plus untracked files.
type GitSource struct {
	Runner func(dir string, args ...string) ([]byte, error)
}

func NewGitSource() *GitSource {
	return &GitSource{Runner: runGit}
}

func runGit(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return out, nil
}

func (g *GitSource) ChangedFiles(root, base, head string) ([]string, error) {
	run := g.Runner
	if run == nil {
		run = runGit
	}
	mb, err := run(root, "merge-base", base, head)
	if err != nil {
		return nil, err
	}
	mergeBase := strings.TrimSpace(string(mb))
	diff, err := run(root, "diff", "--name-only", "--diff-filter=ACDMR", mergeBase, head)
	if err != nil {
		return nil, err
	}
	untracked, err := run(root, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var files []string
	for _, chunk := range [][]byte{diff, untracked} {
		for _, line := range strings.Split(string(chunk), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || seen[line] {
				continue
			}
			seen[line] = true
			files = append(files, filepath.ToSlash(line))
		}
	}
	sort.Strings(files)
	return files, nil
}

// StaticSource returns a fixed list of changed files. Useful in tests.
type StaticSource struct{ Files []string }

func (s StaticSource) ChangedFiles(_, _, _ string) ([]string, error) {
	out := append([]string(nil), s.Files...)
	sort.Strings(out)
	return out, nil
}

// Result is the set of projects impacted by a change set.
type Result struct {
	Changed  []string // files that triggered the selection
	Direct   []string // projects that own a changed file
	Affected []string // Direct plus transitive reverse dependents
	Global   bool     // true when a global input changed
}

// Resolve maps changed files to projects and walks the reverse graph.
func Resolve(ws *workspace.Workspace, files []string) Result {
	res := Result{Changed: append([]string(nil), files...)}
	sort.Strings(res.Changed)

	roots := make([]string, 0, len(ws.Projects))
	for _, p := range ws.Projects {
		roots = append(roots, p.Dir)
	}
	sort.Slice(roots, func(i, j int) bool {
		if len(roots[i]) != len(roots[j]) {
			return len(roots[i]) > len(roots[j]) // longest match wins
		}
		return roots[i] < roots[j]
	})
	byDir := map[string]string{}
	for name, p := range ws.Projects {
		byDir[p.Dir] = name
	}

	direct := map[string]bool{}
	for _, f := range files {
		f = path.Clean(f)
		if matchesGlobal(ws, f) {
			res.Global = true
			continue
		}
		if owner := ownerOf(f, roots); owner != "" {
			direct[byDir[owner]] = true
		}
	}

	if res.Global {
		res.Direct = ws.ProjectNames()
		res.Affected = append([]string(nil), res.Direct...)
		return res
	}

	res.Direct = sortedKeys(direct)
	affected := ws.Graph().Downstream(res.Direct...)
	res.Affected = sortedKeys(affected)
	return res
}

func matchesGlobal(ws *workspace.Workspace, file string) bool {
	for _, g := range ws.Config.GlobalInputs {
		g = path.Clean(g)
		if ok, _ := doublestar.Match(g, file); ok {
			return true
		}
		if file == g || strings.HasPrefix(file, strings.TrimSuffix(g, "/**")+"/") {
			if !strings.ContainsAny(g, "*?[") {
				return file == g
			}
			return true
		}
	}
	return false
}

func ownerOf(file string, roots []string) string {
	for _, root := range roots {
		if file == root || strings.HasPrefix(file, root+"/") {
			return root
		}
	}
	return ""
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// FindChanged is a convenience that combines a ChangeSource with Resolve.
func FindChanged(ws *workspace.Workspace, src ChangeSource, base, head string) (Result, error) {
	if head == "" {
		head = "HEAD"
	}
	if _, err := os.Stat(filepath.Join(ws.Root, ".git")); err != nil && src == nil {
		return Result{}, fmt.Errorf("not a git repository: %s", ws.Root)
	}
	if src == nil {
		src = NewGitSource()
	}
	files, err := src.ChangedFiles(ws.Root, base, head)
	if err != nil {
		return Result{}, err
	}
	return Resolve(ws, files), nil
}
