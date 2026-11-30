package desktop

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/storage"
)

func TestDesktopWorkflow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	store, err := storage.Open(filepath.Join(dir, "demo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	b := New(ctx, store)

	demo, err := b.OpenDemo()
	if err != nil || !demo.Synthetic || len(demo.Graph.Nodes) != 10 {
		t.Fatalf("demo: %v, %v", demo.ID, err)
	}
	reopened, err := b.OpenDemo()
	if err != nil || reopened.ID != demo.ID {
		t.Fatalf("reopen demo: %v, %v", reopened.ID, err)
	}
	walk, err := b.Query(demo.ID, "trace", "demo:host", "demo:vulnerability", graph.Query{Depth: 8, Limit: 50})
	if err != nil || len(walk.Edges) != 5 || len(walk.Edges[0].Evidence) == 0 {
		t.Fatalf("demo trace: %v, %v", walk, err)
	}

	payload := []byte("module example.org/desktop-fixture\n\ngo 1.26.11\n")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	id, err := b.StartScan("project", dir, false)
	if err != nil {
		t.Fatal(err)
	}
	var scanID string
	for scanID == "" {
		status, err := b.ScanStatus(id)
		if err != nil || status.State == "failed" {
			t.Fatalf("scan status: %v, %v", status, err)
		}
		if status.State == "complete" {
			scanID = status.SnapshotID
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}

	rows, err := b.Snapshots(0, 25)
	if err != nil || len(rows) != 2 {
		t.Fatalf("snapshot history: %v, %v", rows, err)
	}
	if rows[0].ID != scanID || !rows[0].Complete || rows[0].Synthetic ||
		rows[1].ID != demo.ID || !rows[1].Synthetic {
		t.Fatalf("snapshot history statuses: %+v", rows)
	}
	diff, err := b.Compare(demo.ID, scanID)
	if err != nil || len(diff.Nodes.Added) != 1 || diff.RemovalConfirmed {
		t.Fatalf("snapshot diff: %v, %v", diff, err)
	}
	var data bytes.Buffer
	if err := b.Export(demo.ID, &data); err != nil {
		t.Fatal(err)
	}
	if err := b.Delete(demo.ID); err != nil {
		t.Fatal(err)
	}
	imported, err := b.Import(&data)
	if err != nil || imported.ID != demo.ID || !imported.Synthetic {
		t.Fatalf("import: %v, %v", imported.ID, err)
	}
}
