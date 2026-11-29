// Package graph implements an indexed, directed graph with evidence-backed edges.
package graph

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/DELMEERs/hattical/internal/evidence"
)

type Kind string

const (
	Host          Kind = "host"
	Process       Kind = "process"
	Binary        Kind = "binary"
	Connection    Kind = "connection"
	Endpoint      Kind = "endpoint"
	Project       Kind = "project"
	Module        Kind = "module"
	Vulnerability Kind = "vulnerability"
)

type Relation string

const (
	Runs           Relation = "RUNS"
	Spawns         Relation = "SPAWNS"
	Executes       Relation = "EXECUTES"
	Opens          Relation = "OPENS"
	ConnectsTo     Relation = "CONNECTS_TO"
	DependsOn      Relation = "DEPENDS_ON"
	ContainsModule Relation = "CONTAINS_MODULE"
	AffectedBy     Relation = "AFFECTED_BY"
)

// Metadata is a versioned typed vocabulary. Empty fields mean unknown, never absent.
type Metadata struct {
	OS            string `json:"os,omitempty"`
	Path          string `json:"path,omitempty"`
	Version       string `json:"version,omitempty"`
	Ecosystem     string `json:"ecosystem,omitempty"`
	PID           int    `json:"pid,omitempty"`
	PPID          int    `json:"ppid,omitempty"`
	StartTicks    string `json:"start_ticks,omitempty"`
	BootID        string `json:"boot_id,omitempty"`
	State         string `json:"state,omitempty"`
	Protocol      string `json:"protocol,omitempty"`
	Local         string `json:"local,omitempty"`
	Remote        string `json:"remote,omitempty"`
	Namespace     string `json:"namespace,omitempty"`
	Indirect      bool   `json:"indirect,omitempty"`
	Replacement   string `json:"replacement,omitempty"`
	Scope         string `json:"scope,omitempty"`
	Public        bool   `json:"public,omitempty"`
	URL           string `json:"url,omitempty"`
	Applicability string `json:"applicability,omitempty"`
	Synthetic     bool   `json:"synthetic,omitempty"`
	Checksum      string `json:"checksum,omitempty"`
}
type Node struct {
	ID       string   `json:"id"`
	Type     Kind     `json:"type"`
	Name     string   `json:"name"`
	Metadata Metadata `json:"metadata"`
	Evidence []string `json:"evidence"`
}
type Edge struct {
	Metadata Metadata `json:"metadata"`
	ID       string   `json:"id"`
	Source   string   `json:"source"`
	Target   string   `json:"target"`
	Type     Relation `json:"type"`
	Evidence []string `json:"evidence"`
}
type Document struct {
	Nodes    []Node              `json:"nodes"`
	Edges    []Edge              `json:"edges"`
	Evidence []evidence.Evidence `json:"evidence"`
}
type Graph struct {
	mu      sync.RWMutex
	nodes   map[string]Node
	edges   map[string]Edge
	proof   map[string]evidence.Evidence
	out, in map[string]map[string]bool
}

func New() *Graph {
	return &Graph{nodes: map[string]Node{}, edges: map[string]Edge{}, proof: map[string]evidence.Evidence{}, out: map[string]map[string]bool{}, in: map[string]map[string]bool{}}
}

var pairs = map[Relation][][2]Kind{Runs: {{Host, Process}}, Spawns: {{Process, Process}}, Executes: {{Process, Binary}}, Opens: {{Process, Connection}}, ConnectsTo: {{Connection, Endpoint}}, DependsOn: {{Project, Module}, {Module, Module}}, ContainsModule: {{Binary, Module}, {Project, Module}}, AffectedBy: {{Module, Vulnerability}}}

func cloneNode(n Node) Node { n.Evidence = append([]string{}, n.Evidence...); return n }
func cloneEdge(e Edge) Edge { e.Evidence = append([]string{}, e.Evidence...); return e }
func union(a, b []string) []string {
	m := map[string]bool{}
	for _, s := range append(append([]string{}, a...), b...) {
		m[s] = true
	}
	r := []string{}
	for s := range m {
		r = append(r, s)
	}
	sort.Strings(r)
	return r
}
func (g *Graph) AddEvidence(e evidence.Evidence) error {
	if err := e.Validate(); err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if old, ok := g.proof[e.ID]; ok && old != e {
		return fmt.Errorf("conflicting evidence %s", e.ID)
	}
	g.proof[e.ID] = e
	return nil
}
func (g *Graph) checkProof(ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("evidence required")
	}
	for _, id := range ids {
		if _, ok := g.proof[id]; !ok {
			return fmt.Errorf("unknown evidence %s", id)
		}
	}
	return nil
}
func (g *Graph) AddNode(n Node) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	valid := false
	for _, k := range []Kind{Host, Process, Binary, Connection, Endpoint, Project, Module, Vulnerability} {
		valid = valid || n.Type == k
	}
	if n.ID == "" || n.Name == "" || !valid {
		return fmt.Errorf("invalid node")
	}
	if err := g.checkProof(n.Evidence); err != nil {
		return err
	}
	if old, ok := g.nodes[n.ID]; ok {
		if old.Type != n.Type || old.Name != n.Name || old.Metadata != n.Metadata {
			return fmt.Errorf("conflicting node %s", n.ID)
		}
		n.Evidence = union(old.Evidence, n.Evidence)
	} else {
		n.Evidence = union(nil, n.Evidence)
	}
	g.nodes[n.ID] = cloneNode(n)
	return nil
}
func (g *Graph) AddEdge(e Edge) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	a, aok := g.nodes[e.Source]
	b, bok := g.nodes[e.Target]
	valid := false
	for _, p := range pairs[e.Type] {
		valid = valid || (a.Type == p[0] && b.Type == p[1])
	}
	if !aok || !bok || !valid {
		return fmt.Errorf("invalid edge endpoints or relation")
	}
	if err := g.checkProof(e.Evidence); err != nil {
		return err
	}
	id := evidence.ID("edge", e.Source, string(e.Type), e.Target, e.Metadata.Scope)
	if e.ID != "" && e.ID != id {
		return fmt.Errorf("invalid edge identity")
	}
	e.ID = id
	if old, ok := g.edges[id]; ok {
		if old.Metadata != e.Metadata {
			return fmt.Errorf("conflicting edge %s", id)
		}
		e.Evidence = union(old.Evidence, e.Evidence)
	} else {
		e.Evidence = union(nil, e.Evidence)
	}
	g.edges[id] = cloneEdge(e)
	if g.out[e.Source] == nil {
		g.out[e.Source] = map[string]bool{}
	}
	if g.in[e.Target] == nil {
		g.in[e.Target] = map[string]bool{}
	}
	g.out[e.Source][id] = true
	g.in[e.Target][id] = true
	return nil
}
func (g *Graph) Node(id string) (Node, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	n, ok := g.nodes[id]
	return cloneNode(n), ok
}
func (g *Graph) Edge(id string) (Edge, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	e, ok := g.edges[id]
	return cloneEdge(e), ok
}
func (g *Graph) Evidence(id string) (evidence.Evidence, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	e, ok := g.proof[id]
	return e, ok
}
func (g *Graph) Document() Document {
	g.mu.RLock()
	defer g.mu.RUnlock()
	d := Document{Nodes: []Node{}, Edges: []Edge{}, Evidence: []evidence.Evidence{}}
	for _, n := range g.nodes {
		d.Nodes = append(d.Nodes, cloneNode(n))
	}
	for _, e := range g.edges {
		d.Edges = append(d.Edges, cloneEdge(e))
	}
	for _, e := range g.proof {
		d.Evidence = append(d.Evidence, e)
	}
	sort.Slice(d.Nodes, func(i, j int) bool { return d.Nodes[i].ID < d.Nodes[j].ID })
	sort.Slice(d.Edges, func(i, j int) bool { return d.Edges[i].ID < d.Edges[j].ID })
	sort.Slice(d.Evidence, func(i, j int) bool { return d.Evidence[i].ID < d.Evidence[j].ID })
	return d
}
func From(d Document) (*Graph, error) {
	g := New()
	for _, e := range d.Evidence {
		if err := g.AddEvidence(e); err != nil {
			return nil, err
		}
	}
	for _, n := range d.Nodes {
		if err := g.AddNode(n); err != nil {
			return nil, err
		}
	}
	for _, e := range d.Edges {
		if err := g.AddEdge(e); err != nil {
			return nil, err
		}
	}
	return g, nil
}
func (g *Graph) Validate() error              { _, err := From(g.Document()); return err }
func (g *Graph) MarshalJSON() ([]byte, error) { return json.Marshal(g.Document()) }
func (g *Graph) Search(text string, kind Kind, offset, limit int) ([]Node, error) {
	if offset < 0 || limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("invalid pagination")
	}
	d := g.Document()
	r := []Node{}
	for _, n := range d.Nodes {
		if (kind == "" || kind == n.Type) && strings.Contains(strings.ToLower(n.Name), strings.ToLower(text)) {
			r = append(r, n)
		}
	}
	if offset >= len(r) {
		return []Node{}, nil
	}
	return r[offset:min(offset+limit, len(r))], nil
}

type Query struct {
	Depth   int    `json:"depth"`
	Limit   int    `json:"limit"`
	Reverse bool   `json:"reverse"`
	Types   []Kind `json:"types,omitempty"`
}
type Walk struct {
	Nodes     []Node `json:"nodes"`
	Edges     []Edge `json:"edges"`
	Truncated bool   `json:"truncated"`
}

func (g *Graph) incident(id string, reverse bool) []Edge {
	g.mu.RLock()
	defer g.mu.RUnlock()
	idx := g.out
	if reverse {
		idx = g.in
	}
	r := []Edge{}
	for eid := range idx[id] {
		r = append(r, cloneEdge(g.edges[eid]))
	}
	sort.Slice(r, func(i, j int) bool { return r[i].ID < r[j].ID })
	return r
}
func allowed(k Kind, ks []Kind) bool {
	if len(ks) == 0 {
		return true
	}
	for _, v := range ks {
		if k == v {
			return true
		}
	}
	return false
}

// BFS is bounded. Filtering applies to traversed nodes, except the starting node.
func (g *Graph) BFS(start string, q Query) (Walk, error) {
	r := Walk{Nodes: []Node{}, Edges: []Edge{}}
	if q.Depth < 0 || q.Depth > 32 || q.Limit < 1 || q.Limit > 10000 {
		return r, fmt.Errorf("query bounds: depth 0..32, limit 1..10000")
	}
	n, ok := g.Node(start)
	if !ok {
		return r, fmt.Errorf("node not found: %s", start)
	}
	r.Nodes = append(r.Nodes, n)
	seen := map[string]bool{start: true}
	edges := map[string]bool{}
	depth := map[string]int{start: 0}
	for i := 0; i < len(r.Nodes); i++ {
		n := r.Nodes[i]
		for _, e := range g.incident(n.ID, q.Reverse) {
			next := e.Target
			if q.Reverse {
				next = e.Source
			}
			nn, ok := g.Node(next)
			if !ok || !allowed(nn.Type, q.Types) {
				continue
			}
			if depth[n.ID] >= q.Depth {
				if !seen[next] {
					r.Truncated = true
				}
				continue
			}
			if !seen[next] {
				if len(r.Nodes) >= q.Limit {
					r.Truncated = true
					continue
				}
				seen[next] = true
				depth[next] = depth[n.ID] + 1
				r.Nodes = append(r.Nodes, nn)
			}
			if !edges[e.ID] {
				if len(r.Edges) >= min(q.Limit*8, 50000) {
					r.Truncated = true
					return r, nil
				}
				edges[e.ID] = true
				r.Edges = append(r.Edges, e)
			}
		}
	}
	return r, nil
}
func (g *Graph) ShortestPath(from, to string, q Query) (Walk, error) {
	w, err := g.BFS(from, q)
	if err != nil {
		return w, err
	}
	if _, ok := g.Node(to); !ok {
		return Walk{}, fmt.Errorf("node not found: %s", to)
	}
	parent := map[string]Edge{}
	seen := map[string]bool{from: true}
	for _, e := range w.Edges {
		a, b := e.Source, e.Target
		if q.Reverse {
			a, b = b, a
		}
		if seen[a] && !seen[b] {
			seen[b] = true
			parent[b] = e
		}
	}
	if !seen[to] {
		return Walk{Nodes: []Node{}, Edges: []Edge{}, Truncated: w.Truncated}, nil
	}
	r := Walk{Nodes: []Node{}, Edges: []Edge{}}
	for id := to; ; {
		n, _ := g.Node(id)
		r.Nodes = append(r.Nodes, n)
		if id == from {
			break
		}
		e := parent[id]
		r.Edges = append(r.Edges, e)
		id = e.Source
		if q.Reverse {
			id = e.Target
		}
	}
	for i, j := 0, len(r.Nodes)-1; i < j; i, j = i+1, j-1 {
		r.Nodes[i], r.Nodes[j] = r.Nodes[j], r.Nodes[i]
	}
	for i, j := 0, len(r.Edges)-1; i < j; i, j = i+1, j-1 {
		r.Edges[i], r.Edges[j] = r.Edges[j], r.Edges[i]
	}
	return r, nil
}
func (g *Graph) Subgraph(start string, q Query) (Document, bool, error) {
	w, err := g.BFS(start, q)
	if err != nil {
		return Document{}, false, err
	}
	d := Document{Nodes: w.Nodes, Edges: w.Edges, Evidence: []evidence.Evidence{}}
	ids := map[string]bool{}
	for _, n := range d.Nodes {
		for _, id := range n.Evidence {
			ids[id] = true
		}
	}
	for _, e := range d.Edges {
		for _, id := range e.Evidence {
			ids[id] = true
		}
	}
	for id := range ids {
		e, _ := g.Evidence(id)
		d.Evidence = append(d.Evidence, e)
	}
	ng, err := From(d)
	if err != nil {
		return Document{}, false, err
	}
	return ng.Document(), w.Truncated, nil
}
func Equal(a, b any) bool { return reflect.DeepEqual(a, b) }
