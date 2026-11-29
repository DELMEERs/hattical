package software

import (
	"context"
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/correlation"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestManifestAndCorrelation(t *testing.T) {
	dir := t.TempDir()
	data := "module example.org/app\n\ngo 1.26\nrequire (\nexample.org/lib v1.2.3\nexample.org/local v0.1.0 // indirect\n)\nreplace example.org/local => ../local\n"
	if e := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "go.sum"), []byte("example.org/lib v1.2.3 h1:fixture\n"), 0600); e != nil {
		t.Fatal(e)
	}
	r := (Collector{Project: dir}).Collect(context.Background())
	if !r.Report.Complete || len(r.Graph.Nodes) != 3 {
		t.Fatalf("%+v", r)
	}
	b := collector.New("build")
	p := b.Proof("binary", "read", evidence.Observed, "")
	b.Node(graph.Node{ID: "bin", Type: graph.Binary, Name: "bin", Evidence: []string{p}})
	AddInfo(b, "bin", "fixture", &debug.BuildInfo{Deps: []*debug.Module{{Path: "example.org/lib", Version: "v1.2.3"}}})
	g, reports := correlation.Merge(r, b.Result())
	for _, report := range reports {
		if !report.Complete {
			t.Fatal(report)
		}
	}
	if _, ok := g.Node(ModuleID("example.org/lib", "v1.2.3", "")); !ok {
		t.Fatal("not correlated")
	}
	if len(g.Document().Nodes) != 4 {
		t.Fatal("deduplication")
	}
}
func TestManifestErrorsAndCancellation(t *testing.T) {
	r := (Collector{Project: t.TempDir()}).Collect(context.Background())
	if r.Report.Complete {
		t.Fatal("missing manifest complete")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if (Collector{Project: "."}).Collect(ctx).Report.Complete {
		t.Fatal("cancel complete")
	}
}
