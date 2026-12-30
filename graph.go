package bazelworkspace

import (
	"slices"
	"sort"
)

// LoadGraph tracks directed Starlark load() relationships between files.
type LoadGraph struct {
	imports   map[string][]string
	importers map[string][]string
	seenEdge  map[edgeKey]struct{}
	nodes     map[string]struct{}
}

type edgeKey struct {
	from, to string
}

// NewLoadGraph returns an empty LoadGraph.
func NewLoadGraph() *LoadGraph {
	return &LoadGraph{
		imports:   make(map[string][]string),
		importers: make(map[string][]string),
		seenEdge:  make(map[edgeKey]struct{}),
		nodes:     make(map[string]struct{}),
	}
}

// AddEdge records that from loads to. Duplicate edges are ignored.
func (g *LoadGraph) AddEdge(from, to string) {
	if from == "" || to == "" {
		return
	}
	g.nodes[from] = struct{}{}
	g.nodes[to] = struct{}{}
	k := edgeKey{from: from, to: to}
	if _, exists := g.seenEdge[k]; exists {
		return
	}
	g.seenEdge[k] = struct{}{}
	g.imports[from] = append(g.imports[from], to)
	g.importers[to] = append(g.importers[to], from)
}

// Imports returns the sorted direct dependencies of file.
func (g *LoadGraph) Imports(file string) []string {
	out := slices.Clone(g.imports[file])
	sort.Strings(out)
	return out
}

// Importers returns the sorted direct dependents of file.
func (g *LoadGraph) Importers(file string) []string {
	out := slices.Clone(g.importers[file])
	sort.Strings(out)
	return out
}

// AllImports returns the sorted transitive dependencies of file (excluding file
// itself unless reachable through a cycle).
func (g *LoadGraph) AllImports(file string) []string {
	return g.traverse(file, g.imports)
}

// AllImporters returns the sorted transitive dependents of file.
func (g *LoadGraph) AllImporters(file string) []string {
	return g.traverse(file, g.importers)
}

func (g *LoadGraph) traverse(start string, adj map[string][]string) []string {
	visited := make(map[string]bool)
	stack := slices.Clone(adj[start])
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[n] {
			continue
		}
		visited[n] = true
		stack = append(stack, adj[n]...)
	}
	if len(visited) == 0 {
		return nil
	}
	out := make([]string, 0, len(visited))
	for n := range visited {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// DetectCycles finds cycles in the load graph in deterministic order.
// Each returned slice is a closed cycle [a, b, ..., a].
func (g *LoadGraph) DetectCycles() [][]string {
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	nodes := make([]string, 0, len(g.nodes))
	for n := range g.nodes {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)

	state := make(map[string]int, len(nodes))
	var path []string
	var cycles [][]string

	var dfs func(u string)
	dfs = func(u string) {
		state[u] = visiting
		path = append(path, u)
		neighbors := slices.Clone(g.imports[u])
		sort.Strings(neighbors)
		for _, v := range neighbors {
			switch state[v] {
			case unvisited:
				dfs(v)
			case visiting:
				if idx := slices.Index(path, v); idx >= 0 {
					cycle := make([]string, 0, len(path)-idx+1)
					cycle = append(cycle, path[idx:]...)
					cycle = append(cycle, v)
					cycles = append(cycles, cycle)
				}
			}
		}
		path = path[:len(path)-1]
		state[u] = done
	}

	for _, n := range nodes {
		if state[n] == unvisited {
			dfs(n)
		}
	}
	return cycles
}
