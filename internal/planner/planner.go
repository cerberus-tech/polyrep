// Package planner expands requested tasks into a task-level DAG.
//
// Task dependencies follow the Turborepo/Nx convention:
//
//	"^build" - run build in every upstream project first
//	"lint"   - run lint in the same project first
//
// If an upstream project does not define the task, the planner looks through
// it to that project's own dependencies, so ordering is preserved across
// projects that don't participate in a given task.
package planner

import (
	"fmt"
	"sort"
	"strings"

	"github.com/cerberus-tech/polyrep/internal/config"
	"github.com/cerberus-tech/polyrep/internal/graph"
	"github.com/cerberus-tech/polyrep/internal/workspace"
)

// Task is a single unit of work: one task in one project.
type Task struct {
	ID      string // "project:task"
	Name    string
	Project *workspace.Project
	Config  config.TaskConfig
}

type Plan struct {
	Graph *graph.Graph[string]
	Tasks map[string]*Task
}

// ID formats the canonical task identifier.
func ID(project, task string) string { return project + ":" + task }

// Order returns task IDs in a deterministic topological order.
func (p *Plan) Order() []string {
	order, _ := p.Graph.TopoSort() // acyclic: verified in Build
	return order
}

// Build creates a plan for running taskNames in the given projects (all
// projects when empty). Required upstream tasks are always included.
func Build(ws *workspace.Workspace, taskNames, projects []string) (*Plan, error) {
	if c := ws.Graph().FindCycle(); c != nil {
		return nil, fmt.Errorf("project graph: %w", &graph.CycleError[string]{Path: c})
	}
	if len(projects) == 0 {
		projects = ws.ProjectNames()
	}
	for _, name := range projects {
		if _, ok := ws.Projects[name]; !ok {
			return nil, fmt.Errorf("unknown project %q", name)
		}
	}

	b := &builder{ws: ws, plan: &Plan{Graph: graph.New[string](), Tasks: map[string]*Task{}}}
	found := false
	for _, tn := range taskNames {
		for _, pn := range projects {
			if _, ok := ws.Projects[pn].Tasks[tn]; ok {
				found = true
				b.add(pn, tn)
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("no project defines task(s) %s", strings.Join(taskNames, ", "))
	}
	if c := b.plan.Graph.FindCycle(); c != nil {
		return nil, fmt.Errorf("task graph: %w", &graph.CycleError[string]{Path: c})
	}
	return b.plan, nil
}

type builder struct {
	ws   *workspace.Workspace
	plan *Plan
}

func (b *builder) add(project, task string) string {
	id := ID(project, task)
	if _, ok := b.plan.Tasks[id]; ok {
		return id
	}
	p := b.ws.Projects[project]
	cfg := p.Tasks[task]
	b.plan.Tasks[id] = &Task{ID: id, Name: task, Project: p, Config: cfg}
	b.plan.Graph.AddNode(id)

	for _, dep := range cfg.DependsOn {
		if upstream, ok := strings.CutPrefix(dep, "^"); ok {
			for _, target := range b.upstreamProviders(project, upstream) {
				b.plan.Graph.AddEdge(id, b.add(target, upstream))
			}
			continue
		}
		if _, ok := p.Tasks[dep]; ok {
			b.plan.Graph.AddEdge(id, b.add(project, dep))
		}
	}
	return id
}

// upstreamProviders returns the nearest upstream projects of project that
// define task, looking through projects that don't.
func (b *builder) upstreamProviders(project, task string) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(name string)
	walk = func(name string) {
		for _, d := range b.ws.Projects[name].Deps {
			if seen[d] {
				continue
			}
			seen[d] = true
			if _, ok := b.ws.Projects[d].Tasks[task]; ok {
				out = append(out, d)
			} else {
				walk(d)
			}
		}
	}
	walk(project)
	sort.Strings(out)
	return out
}
