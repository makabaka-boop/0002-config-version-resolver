// Package graph builds the dependency graph for a manifest and its locked
// results, exposing nodes and edges for front-end rendering.
package graph

import (
	"sort"

	"config-version-resolver/internal/model"
)

// Node is a locked package vertex in the dependency graph.
type Node struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Edge is a directed dependency from one package to another.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Graph is the rendered node/edge representation consumed by the front end.
type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Build constructs a deterministic dependency graph. Nodes come from the locked
// results; edges come from each package's declared dependencies. Both slices are
// sorted so repeated calls for the same input produce identical output.
func Build(packages []model.Package, results []model.ResolutionResult) Graph {
	nodes := make([]Node, 0, len(results))
	for _, r := range results {
		nodes = append(nodes, Node{Name: r.PackageName, Version: r.LockedVersion})
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })

	edgeSet := make(map[[2]string]bool)
	edges := make([]Edge, 0)
	for _, p := range packages {
		for _, d := range p.Dependencies {
			key := [2]string{p.Name, d.Name}
			if edgeSet[key] {
				continue
			}
			edgeSet[key] = true
			edges = append(edges, Edge{From: p.Name, To: d.Name})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})
	if edges == nil {
		edges = []Edge{}
	}
	return Graph{Nodes: nodes, Edges: edges}
}
