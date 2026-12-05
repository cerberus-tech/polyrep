// Package config defines the YAML schema for polyrep workspaces and projects
// and provides loading, validation and pipeline-default merging.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	WorkspaceFile   = "polyrep.yaml"
	ProjectFile     = "project.yaml"
	DefaultCacheDir = ".polyrep/cache"
	SchemaVersion   = 1
)

// Workspace is the root polyrep.yaml.
type Workspace struct {
	Version      int                   `yaml:"version"`
	Projects     []string              `yaml:"projects"`
	Cache        CacheConfig           `yaml:"cache"`
	GlobalInputs []string              `yaml:"globalInputs"`
	GlobalEnv    []string              `yaml:"globalEnv"`
	Parallelism  int                   `yaml:"parallelism"`
	Pipeline     map[string]TaskConfig `yaml:"pipeline"`
}

type CacheConfig struct {
	Dir     string `yaml:"dir"`
	Enabled *bool  `yaml:"enabled"`
}

// IsEnabled reports whether caching is on; it defaults to true.
func (c CacheConfig) IsEnabled() bool { return c.Enabled == nil || *c.Enabled }

// Project is a per-project project.yaml.
type Project struct {
	Name      string                `yaml:"name"`
	Language  string                `yaml:"language"`
	Tags      []string              `yaml:"tags"`
	DependsOn []string              `yaml:"dependsOn"`
	Tasks     map[string]TaskConfig `yaml:"tasks"`
}

// TaskConfig is used both for pipeline defaults and project task definitions.
// Pointer/nil slices distinguish "unset" from "explicitly empty" so that
// project tasks can override pipeline defaults precisely.
type TaskConfig struct {
	Command   string   `yaml:"command"`
	DependsOn []string `yaml:"dependsOn"`
	Inputs    []string `yaml:"inputs"`
	Outputs   []string `yaml:"outputs"`
	Env       []string `yaml:"env"`
	Cache     *bool    `yaml:"cache"`
}

// Merge returns the task resulting from applying override on top of base.
func Merge(base, override TaskConfig) TaskConfig {
	out := base
	if override.Command != "" {
		out.Command = override.Command
	}
	if override.DependsOn != nil {
		out.DependsOn = override.DependsOn
	}
	if override.Inputs != nil {
		out.Inputs = override.Inputs
	}
	if override.Outputs != nil {
		out.Outputs = override.Outputs
	}
	if override.Env != nil {
		out.Env = override.Env
	}
	if override.Cache != nil {
		out.Cache = override.Cache
	}
	return out
}

// Cacheable reports whether task results may be cached; defaults to true.
func (t TaskConfig) Cacheable() bool { return t.Cache == nil || *t.Cache }

// LoadWorkspace parses and validates a polyrep.yaml file.
func LoadWorkspace(path string) (*Workspace, error) {
	var ws Workspace
	if err := decodeFile(path, &ws); err != nil {
		return nil, err
	}
	if ws.Version == 0 {
		ws.Version = SchemaVersion
	}
	if ws.Cache.Dir == "" {
		ws.Cache.Dir = DefaultCacheDir
	}
	if err := ws.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &ws, nil
}

func (ws *Workspace) Validate() error {
	var errs []error
	if ws.Version != SchemaVersion {
		errs = append(errs, fmt.Errorf("unsupported version %d (expected %d)", ws.Version, SchemaVersion))
	}
	if len(ws.Projects) == 0 {
		errs = append(errs, errors.New("projects: at least one glob is required"))
	}
	if ws.Parallelism < 0 {
		errs = append(errs, errors.New("parallelism: must be >= 0"))
	}
	for _, name := range sortedKeys(ws.Pipeline) {
		if err := validateDeps(ws.Pipeline[name].DependsOn); err != nil {
			errs = append(errs, fmt.Errorf("pipeline.%s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// LoadProject parses and validates a project.yaml file.
func LoadProject(path string) (*Project, error) {
	var p Project
	if err := decodeFile(path, &p); err != nil {
		return nil, err
	}
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &p, nil
}

func (p *Project) Validate() error {
	var errs []error
	if p.Name == "" {
		errs = append(errs, errors.New("name: required"))
	} else if strings.ContainsAny(p.Name, " :^\t") {
		errs = append(errs, fmt.Errorf("name %q: must not contain spaces, ':' or '^'", p.Name))
	}
	seen := map[string]bool{}
	for _, d := range p.DependsOn {
		if d == p.Name {
			errs = append(errs, fmt.Errorf("dependsOn: project %q depends on itself", d))
		}
		if seen[d] {
			errs = append(errs, fmt.Errorf("dependsOn: duplicate dependency %q", d))
		}
		seen[d] = true
	}
	for _, name := range sortedKeys(p.Tasks) {
		if err := validateDeps(p.Tasks[name].DependsOn); err != nil {
			errs = append(errs, fmt.Errorf("tasks.%s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

func validateDeps(deps []string) error {
	for _, d := range deps {
		if strings.TrimPrefix(d, "^") == "" {
			return fmt.Errorf("dependsOn: invalid entry %q", d)
		}
	}
	return nil
}

func decodeFile(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", filepath.ToSlash(path), err)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
