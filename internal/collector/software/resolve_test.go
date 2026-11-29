package software

import (
	"context"
	"github.com/DELMEERs/hattical/internal/graph"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineLocalReplacementResolution(t *testing.T) {
	dir := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/app\ngo 1.26.0\nrequire example.org/lib v1.0.0\nreplace example.org/lib => ./lib\nreplace example.org/dep => ./dep\n")
	write("lib/go.mod", "module example.org/lib\ngo 1.26.0\nrequire example.org/dep v1.0.0\n")
	write("dep/go.mod", "module example.org/dep\ngo 1.26.0\n")
	r := (Collector{Project: dir, ResolveCached: true}).Collect(context.Background())
	if !r.Report.Complete {
		t.Fatal(r.Report)
	}
	found := false
	for _, e := range r.Graph.Edges {
		if e.Type == graph.DependsOn && e.Metadata.Scope == "resolved" {
			found = true
		}
	}
	if !found {
		t.Fatal("resolved graph missing")
	}
}
