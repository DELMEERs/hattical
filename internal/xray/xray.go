// Package xray provides structured explanations over a validated graph.
package xray

import (
	"fmt"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
)

type Engine struct{ G *graph.Graph }
type Inspection struct {
	Node     graph.Node          `json:"node"`
	Evidence []evidence.Evidence `json:"evidence"`
}
type Explanation struct {
	Edges    []graph.Edge        `json:"edges"`
	Evidence []evidence.Evidence `json:"evidence"`
}

func (e Engine) Inspect(id string) (Inspection, error) {
	n, ok := e.G.Node(id)
	if !ok {
		return Inspection{}, fmt.Errorf("node not found: %s", id)
	}
	r := Inspection{Node: n, Evidence: []evidence.Evidence{}}
	for _, id := range n.Evidence {
		p, _ := e.G.Evidence(id)
		r.Evidence = append(r.Evidence, p)
	}
	return r, nil
}
func (e Engine) Expand(id string, q graph.Query) (graph.Walk, error) { return e.G.BFS(id, q) }
func (e Engine) Trace(a, b string, q graph.Query) (graph.Walk, error) {
	return e.G.ShortestPath(a, b, q)
}
func (e Engine) Impact(id string, q graph.Query) (graph.Walk, error) {
	q.Reverse = true
	return e.G.BFS(id, q)
}
func (e Engine) Explain(a, b string) (Explanation, error) {
	r := Explanation{Edges: []graph.Edge{}, Evidence: []evidence.Evidence{}}
	seen := map[string]bool{}
	for _, edge := range e.G.Document().Edges {
		if edge.Source == a && edge.Target == b {
			r.Edges = append(r.Edges, edge)
			for _, id := range edge.Evidence {
				if !seen[id] {
					p, _ := e.G.Evidence(id)
					r.Evidence = append(r.Evidence, p)
					seen[id] = true
				}
			}
		}
	}
	if len(r.Edges) == 0 {
		return r, fmt.Errorf("no observed relation between requested nodes")
	}
	return r, nil
}
