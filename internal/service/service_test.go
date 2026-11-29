package service

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/DELMEERs/hattical/internal/demo"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/storage"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEndToEndAndJobs(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, e := storage.Open(filepath.Join(dir, "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	s := New(store)
	fixture, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(fixture)
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Import(ctx, bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	if e = s.Export(ctx, v.ID, &out); e != nil {
		t.Fatal(e)
	}
	other, e := storage.Open(filepath.Join(dir, "other"))
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	v2, e := New(other).Import(ctx, &out)
	if e != nil || !graph.Equal(v.Graph, v2.Graph) {
		t.Fatal("round trip", e)
	}
	q := graph.Query{Depth: 10, Limit: 100}
	w, e := s.Query(ctx, v.ID, "trace", "demo:host", "demo:vulnerability", q)
	if e != nil || len(w.Edges) != 5 {
		t.Fatal(w, e)
	}
	inspection, e := s.Inspect(ctx, v.ID, "demo:binary")
	if e != nil || len(inspection.Evidence) != 1 {
		t.Fatal(inspection, e)
	}
	explain, e := s.Explain(ctx, v.ID, "demo:process", "demo:binary")
	if e != nil || len(explain.Edges) != 1 {
		t.Fatal(explain, e)
	}
	if _, e = s.Evidence(ctx, v.ID, explain.Evidence[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.Subgraph(ctx, v.ID, "demo:host", q); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Query(ctx, v.ID, "impact", "demo:module", "", q); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Edges(ctx, v.ID, 0, 10); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Summary(ctx, v.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Diff(ctx, v.ID, v.ID); e != nil {
		t.Fatal(e)
	}
	project := filepath.Join(dir, "project")
	if e = os.Mkdir(project, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example.org/fixture\ngo 1.26\nrequire example.org/lib v1.0.0\n"), 0600); e != nil {
		t.Fatal(e)
	}
	collected, e := s.Scan(ctx, ScanRequest{Project: project}, nil)
	if e != nil || len(collected.Graph.Nodes) != 2 {
		t.Fatal(collected, e)
	}
	job, e := s.StartScan(ctx, ScanRequest{Project: project})
	if e != nil {
		t.Fatal(e)
	}
	deadline := time.After(5 * time.Second)
	for {
		status, e := s.ScanStatus(job)
		if e != nil {
			t.Fatal(e)
		}
		if status.State != "running" {
			if status.State != "complete" {
				t.Fatal(status)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("job timeout")
		case <-time.After(time.Millisecond):
		}
	}
	if e = s.CancelScan(job); e != nil {
		t.Fatal(e)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = s.Scan(cancelCtx, ScanRequest{Project: project}, nil); e == nil {
		t.Fatal("cancel accepted")
	}
	if _, e = s.Scan(ctx, ScanRequest{}, nil); e == nil {
		t.Fatal("empty selection")
	}
}

func TestRefreshFromCacheAndErrors(t *testing.T) {
	ctx := context.Background()
	store, e := storage.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	s := New(store)
	fixture, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Save(ctx, fixture); e != nil {
		t.Fatal(e)
	}
	v, result, e := s.Refresh(ctx, fixture.ID, false, nil)
	if e != nil || v.VulnerabilityCheck == nil || len(result.Skipped) != 2 {
		t.Fatal(v, result, e)
	}
	if _, e = s.Load(ctx, v.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Nodes(ctx, v.ID, "", graph.Module, 0, 10); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Snapshots(ctx, 0, 10); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteSnapshot(ctx, v.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ScanStatus("missing"); e == nil {
		t.Fatal("missing job")
	}
	if e = s.CancelScan("missing"); e == nil {
		t.Fatal("missing cancel")
	}
}
