package correlation

import (
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/demo"
	"testing"
)

func TestMergeConflictRetainsResults(t *testing.T) {
	s, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	a := collector.Result{Graph: s.Graph, Report: s.Collectors[0]}
	g, r := Merge(a, a)
	if len(g.Document().Nodes) != len(s.Graph.Nodes) || !r[1].Complete {
		t.Fatal(r)
	}
	a.Graph.Nodes[0].Name = "conflict"
	original, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	g, r = Merge(collector.Result{Graph: original.Graph, Report: original.Collectors[0]}, a)
	if r[1].Complete || len(g.Document().Nodes) != len(original.Graph.Nodes) {
		t.Fatal(r)
	}
}
