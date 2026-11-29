package graph_test

import (
	"encoding/json"
	"fmt"
	"github.com/DELMEERs/hattical/internal/demo"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"sync"
	"testing"
	"time"
)

func fixture(t testing.TB) *graph.Graph {
	t.Helper()
	s, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	g, e := graph.From(s.Graph)
	if e != nil {
		t.Fatal(e)
	}
	return g
}
func TestAlgorithms(t *testing.T) {
	g := fixture(t)
	w, e := g.ShortestPath("demo:host", "demo:vulnerability", graph.Query{Depth: 10, Limit: 100})
	if e != nil || len(w.Edges) != 5 {
		t.Fatalf("path %+v %v", w, e)
	}
	w, e = g.BFS("demo:dependency", graph.Query{Depth: 10, Limit: 100, Reverse: true})
	if e != nil || len(w.Nodes) != 7 {
		t.Fatalf("impact %d %v", len(w.Nodes), e)
	}
	d, tr, e := g.Subgraph("demo:host", graph.Query{Depth: 2, Limit: 3})
	if e != nil || !tr || len(d.Nodes) != 3 {
		t.Fatalf("bounded subgraph %v %v", tr, e)
	}
	if _, e = graph.From(d); e != nil {
		t.Fatal(e)
	}
	if _, e = g.BFS("missing", graph.Query{Depth: 2, Limit: 3}); e == nil {
		t.Fatal("missing accepted")
	}
	if _, e = g.BFS("demo:host", graph.Query{Depth: 33, Limit: 3}); e == nil {
		t.Fatal("depth accepted")
	}
	if _, e = g.Search("", graph.Host, -1, 10); e == nil {
		t.Fatal("negative offset accepted")
	}
	nodes, e := g.Search("synthetic", graph.Process, 0, 10)
	if e != nil || len(nodes) != 2 {
		t.Fatalf("search %v %v", nodes, e)
	}
	a, _ := json.Marshal(g)
	b, _ := json.Marshal(g)
	if string(a) != string(b) {
		t.Fatal("not deterministic")
	}
}
func TestIntegrityAndCopies(t *testing.T) {
	g := fixture(t)
	n, _ := g.Node("demo:host")
	if e := g.AddNode(n); e != nil {
		t.Fatal(e)
	}
	n.Name = "conflict"
	if e := g.AddNode(n); e == nil {
		t.Fatal("conflict accepted")
	}
	n, _ = g.Node("demo:host")
	n.Evidence[0] = "fake"
	old, _ := g.Node(n.ID)
	if old.Evidence[0] == "fake" {
		t.Fatal("alias")
	}
	if e := g.AddEdge(graph.Edge{Source: "demo:host", Target: "demo:vulnerability", Type: graph.Runs}); e == nil {
		t.Fatal("bad relation accepted")
	}
	p := evidence.New("fixture", "unit", evidence.Observed, time.Now(), "")
	if e := g.AddEvidence(p); e != nil {
		t.Fatal(e)
	}
	p.Detail = "conflict"
	if e := g.AddEvidence(p); e == nil {
		t.Fatal("conflicting proof accepted")
	}
	if e := g.Validate(); e != nil {
		t.Fatal(e)
	}
}
func TestCycleConcurrent(t *testing.T) {
	g := fixture(t)
	p := g.Document().Evidence[0].ID
	if e := g.AddEdge(graph.Edge{Source: "demo:dependency", Target: "demo:module", Type: graph.DependsOn, Evidence: []string{p}}); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				n, _ := g.Node("demo:module")
				if e := g.AddNode(n); e != nil {
					t.Error(e)
				}
				w, e := g.BFS("demo:module", graph.Query{Depth: 32, Limit: 100})
				if e != nil || len(w.Nodes) != 3 {
					t.Errorf("cycle %v %v", w, e)
				}
				g.Document()
			}
		}()
	}
	wg.Wait()
}
func BenchmarkBFS(b *testing.B) {
	g := graph.New()
	p := evidence.New("bench", "generated", evidence.Declared, time.Now(), "")
	if e := g.AddEvidence(p); e != nil {
		b.Fatal(e)
	}
	for i := 0; i < 1000; i++ {
		id := fmt.Sprint(i)
		if e := g.AddNode(graph.Node{ID: id, Type: graph.Module, Name: id, Evidence: []string{p.ID}}); e != nil {
			b.Fatal(e)
		}
		if i > 0 {
			if e := g.AddEdge(graph.Edge{Source: fmt.Sprint((i - 1) / 2), Target: id, Type: graph.DependsOn, Evidence: []string{p.ID}}); e != nil {
				b.Fatal(e)
			}
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e := g.BFS("0", graph.Query{Depth: 32, Limit: 1000}); e != nil {
			b.Fatal(e)
		}
	}
}
func BenchmarkSerialize(b *testing.B) {
	g := fixture(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e := json.Marshal(g); e != nil {
			b.Fatal(e)
		}
	}
}
func TestEmptyGraph(t *testing.T) {
	g := graph.New()
	if e := g.Validate(); e != nil {
		t.Fatal(e)
	}
	n, e := g.Search("", "", 0, 10)
	if e != nil || len(n) != 0 {
		t.Fatal(n, e)
	}
}
