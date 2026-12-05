// Package workspace discovers projects under a polyrep root and resolves the
// effective task definitions for each one.
package workspace

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/cerberus-tech/polyrep/internal/config"
	"github.com/cerberus-tech/polyrep/internal/graph"
)

// Workspace is the fully-resolved view of a polyrep repository.
type Workspace struct {
	Root     string // absolute path of the directory containing polyrep.yaml
	Config   *config.Workspace
	Projects map[string]*Project
}

type Project struct {
	Name     string
	Dir      string // slash-separated path relative to Root
	Language string
	Tags     []string
	Deps     []string
	Tasks    map[string]config.TaskConfig // pipeline defaults merged with project overrides
}

// Find walks up from dir until it finds a polyrep.yaml and returns its directory.
func Find(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, config.WorkspaceFile)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s found in this directory or any parent", config.WorkspaceFile)
		}
		dir = parent
	}
}

// Load reads polyrep.yaml at root and every project.yaml matched by its globs.
func Load(root string) (*Workspace, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	wsCfg, err := config.LoadWorkspace(filepath.Join(root, config.WorkspaceFile))
	if err != nil {
		return nil, err
	}
	ws := &Workspace{Root: root, Config: wsCfg, Projects: map[string]*Project{}}

	dirs, err := discover(root, wsCfg.Projects)
	if err != nil {
		return nil, err
	}

	var errs []error
	owners := map[string]string{}
	for _, dir := range dirs {
		file := path.Join(dir, config.ProjectFile)
		pc, err := config.LoadProject(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if prev, dup := owners[pc.Name]; dup {
			errs = append(errs, fmt.Errorf("%s: duplicate project name %q (already defined in %s)", file, pc.Name, prev))
			continue
		}
		owners[pc.Name] = file
		ws.Projects[pc.Name] = resolve(pc, dir, wsCfg)
	}
	errs = append(errs, ws.validate(owners)...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return ws, nil
}

func discover(root string, globs []string) ([]string, error) {
	fsys := os.DirFS(root)
	seen := map[string]bool{}
	var dirs []string
	for _, g := range globs {
		pattern := path.Join(strings.TrimSuffix(g, "/"), config.ProjectFile)
		matches, err := doublestar.Glob(fsys, pattern)
		if err != nil {
			return nil, fmt.Errorf("projects glob %q: %w", g, err)
		}
		for _, m := range matches {
			d := path.Dir(m)
			if !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

func resolve(pc *config.Project, dir string, ws *config.Workspace) *Project {
	p := &Project{
		Name:     pc.Name,
		Dir:      dir,
		Language: pc.Language,
		Tags:     pc.Tags,
		Deps:     append([]string(nil), pc.DependsOn...),
		Tasks:    map[string]config.TaskConfig{},
	}
	sort.Strings(p.Deps)
	for name, t := range pc.Tasks {
		p.Tasks[name] = config.Merge(ws.Pipeline[name], t)
	}
	return p
}

func (ws *Workspace) validate(owners map[string]string) []error {
	var errs []error
	for _, name := range ws.ProjectNames() {
		p := ws.Projects[name]
		for _, d := range p.Deps {
			if _, ok := ws.Projects[d]; !ok {
				errs = append(errs, fmt.Errorf("%s: dependsOn references unknown project %q", owners[name], d))
			}
		}
		for _, tn := range sortedKeys(p.Tasks) {
			if strings.TrimSpace(p.Tasks[tn].Command) == "" {
				errs = append(errs, fmt.Errorf("%s: task %q has no command", owners[name], tn))
			}
		}
	}
	return errs
}

// ProjectNames returns all project names sorted.
func (ws *Workspace) ProjectNames() []string { return sortedKeys(ws.Projects) }

// Graph returns the project dependency graph. It does not check for cycles.
func (ws *Workspace) Graph() *graph.Graph[string] {
	g := graph.New[string]()
	for name, p := range ws.Projects {
		g.AddNode(name)
		for _, d := range p.Deps {
			g.AddEdge(name, d)
		}
	}
	return g
}

// AbsDir returns the absolute directory of a project.
func (ws *Workspace) AbsDir(p *Project) string {
	return filepath.Join(ws.Root, filepath.FromSlash(p.Dir))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
