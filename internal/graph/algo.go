package graph

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// CycleError describes a dependency cycle. Path starts and ends with the same node.
type CycleError[T cmp.Ordered] struct {
	Path []T
}

func (e *CycleError[T]) Error() string {
	parts := make([]string, len(e.Path))
	for i, n := range e.Path {
		parts[i] = fmt.Sprint(n)
	}
	return "cycle detected: " + strings.Join(parts, " -> ")
}

// FindCycle returns the first cycle found by a deterministic three-color DFS,
// or nil when the graph is acyclic.
func (g *Graph[T]) FindCycle() []T {
	const (
		white = iota
		gray
		black
	)
	color := make(map[T]int, len(g.nodes))
	var stack []T
	var cycle []T

	var visit func(n T) bool
	visit = func(n T) bool {
		color[n] = gray
		stack = append(stack, n)
		for _, d := range g.Deps(n) {
			switch color[d] {
			case gray:
				start := slices.Index(stack, d)
				cycle = append(slices.Clone(stack[start:]), d)
				return true
			case white:
				if visit(d) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		return false
	}

	for _, n := range g.Nodes() {
		if color[n] == white && visit(n) {
			return cycle
		}
	}
	return nil
}

// Levels groups nodes into layers using Kahn's algorithm: level 0 has no
// dependencies and every node appears one level after its deepest dependency.
// Nodes within a level are sorted, making the result deterministic.
func (g *Graph[T]) Levels() ([][]T, error) {
	if c := g.FindCycle(); c != nil {
		return nil, &CycleError[T]{Path: c}
	}
	indeg := make(map[T]int, len(g.nodes))
	var current []T
	for n := range g.nodes {
		indeg[n] = len(g.deps[n])
		if indeg[n] == 0 {
			current = append(current, n)
		}
	}
	var levels [][]T
	for len(current) > 0 {
		slices.Sort(current)
		levels = append(levels, current)
		var next []T
		for _, n := range current {
			for d := range g.rdeps[n] {
				indeg[d]--
				if indeg[d] == 0 {
					next = append(next, d)
				}
			}
		}
		current = next
	}
	return levels, nil
}

// TopoSort returns nodes ordered so that every node follows its dependencies.
func (g *Graph[T]) TopoSort() ([]T, error) {
	levels, err := g.Levels()
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(g.nodes))
	for _, l := range levels {
		out = append(out, l...)
	}
	return out, nil
}

func sortedSet[T cmp.Ordered](s map[T]struct{}) []T {
	out := make([]T, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
