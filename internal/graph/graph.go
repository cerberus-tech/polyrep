// Package graph implements a generic directed graph with the algorithms
// polyrep needs to plan work: cycle detection, deterministic topological
// ordering, level grouping and forward/reverse reachability.
//
// Edges point from a node to the nodes it depends on: AddEdge("web", "ui-kit")
// means web depends on ui-kit, so ui-kit is ordered first.
package graph

import "cmp"

type Graph[T cmp.Ordered] struct {
	nodes map[T]struct{}
	deps  map[T]map[T]struct{}
	rdeps map[T]map[T]struct{}
}

func New[T cmp.Ordered]() *Graph[T] {
	return &Graph[T]{
		nodes: map[T]struct{}{},
		deps:  map[T]map[T]struct{}{},
		rdeps: map[T]map[T]struct{}{},
	}
}

func (g *Graph[T]) AddNode(n T) {
	if _, ok := g.nodes[n]; ok {
		return
	}
	g.nodes[n] = struct{}{}
	g.deps[n] = map[T]struct{}{}
	g.rdeps[n] = map[T]struct{}{}
}

// AddEdge records that from depends on to, adding both nodes if needed.
func (g *Graph[T]) AddEdge(from, to T) {
	g.AddNode(from)
	g.AddNode(to)
	g.deps[from][to] = struct{}{}
	g.rdeps[to][from] = struct{}{}
}

func (g *Graph[T]) Has(n T) bool { _, ok := g.nodes[n]; return ok }

func (g *Graph[T]) Len() int { return len(g.nodes) }

// Nodes returns all nodes in sorted order.
func (g *Graph[T]) Nodes() []T { return sortedSet(g.nodes) }

// Deps returns the direct dependencies of n in sorted order.
func (g *Graph[T]) Deps(n T) []T { return sortedSet(g.deps[n]) }

// Dependents returns the nodes that directly depend on n in sorted order.
func (g *Graph[T]) Dependents(n T) []T { return sortedSet(g.rdeps[n]) }

// Reverse returns a new graph with every edge flipped.
func (g *Graph[T]) Reverse() *Graph[T] {
	r := New[T]()
	for n := range g.nodes {
		r.AddNode(n)
	}
	for from, tos := range g.deps {
		for to := range tos {
			r.AddEdge(to, from)
		}
	}
	return r
}

// Subgraph returns the graph induced by keep.
func (g *Graph[T]) Subgraph(keep map[T]bool) *Graph[T] {
	s := New[T]()
	for n := range g.nodes {
		if keep[n] {
			s.AddNode(n)
		}
	}
	for from, tos := range g.deps {
		if !keep[from] {
			continue
		}
		for to := range tos {
			if keep[to] {
				s.AddEdge(from, to)
			}
		}
	}
	return s
}

// Upstream returns the roots plus everything they transitively depend on.
func (g *Graph[T]) Upstream(roots ...T) map[T]bool { return g.walk(g.deps, roots) }

// Downstream returns the roots plus everything that transitively depends on them.
func (g *Graph[T]) Downstream(roots ...T) map[T]bool { return g.walk(g.rdeps, roots) }

func (g *Graph[T]) walk(adj map[T]map[T]struct{}, roots []T) map[T]bool {
	seen := map[T]bool{}
	queue := make([]T, 0, len(roots))
	for _, r := range roots {
		if g.Has(r) && !seen[r] {
			seen[r] = true
			queue = append(queue, r)
		}
	}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for next := range adj[n] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return seen
}
