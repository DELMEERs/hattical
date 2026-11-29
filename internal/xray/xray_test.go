package xray

import (
	"github.com/DELMEERs/hattical/internal/demo"
	"github.com/DELMEERs/hattical/internal/graph"
	"testing"
)

func TestInspectExplain(t *testing.T) {
	s, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	g, e := graph.From(s.Graph)
	if e != nil {
		t.Fatal(e)
	}
	x := Engine{g}
	if _, e = x.Inspect("missing"); e == nil {
		t.Fatal("missing")
	}
	if _, e = x.Explain("demo:host", "demo:vulnerability"); e == nil {
		t.Fatal("invented relation")
	}
	p, e := x.Explain("demo:host", "demo:process")
	if e != nil || len(p.Evidence) != 1 {
		t.Fatal(p, e)
	}
}
