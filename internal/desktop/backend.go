// Package desktop adapts the local service to a desktop renderer.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/DELMEERs/hattical/internal/demo"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/service"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"github.com/DELMEERs/hattical/internal/storage"
)

// Backend keeps the service context alive across renderer requests.
type Backend struct {
	ctx  context.Context
	core *service.Service
}

func New(ctx context.Context, store *storage.Store) *Backend {
	return &Backend{ctx: ctx, core: service.New(store)}
}

func (b *Backend) StartScan(mode, project string, resolveCached bool) (string, error) {
	req := service.ScanRequest{Timeout: 30 * time.Second}
	switch mode {
	case "system":
		req.System = true
	case "project", "hybrid":
		if project == "" {
			return "", fmt.Errorf("select a Go project directory")
		}
		req.System = mode == "hybrid"
		req.Project = project
		req.ResolveCached = resolveCached
	default:
		return "", fmt.Errorf("unknown collector mode")
	}
	return b.core.StartScan(b.ctx, req)
}

func (b *Backend) ScanStatus(id string) (service.JobStatus, error) {
	return b.core.ScanStatus(id)
}

func (b *Backend) CancelScan(id string) error { return b.core.CancelScan(id) }

func (b *Backend) Snapshots(offset, limit int) ([]storage.DesktopSummary, error) {
	return b.core.Store.ListDesktop(b.ctx, offset, limit)
}

func (b *Backend) Load(id string) (snapshot.Snapshot, error) {
	return b.core.Load(b.ctx, id)
}

func (b *Backend) Compare(before, after string) (snapshot.Diff, error) {
	if before == "" || after == "" {
		return snapshot.Diff{}, fmt.Errorf("select two snapshots")
	}
	return b.core.Diff(b.ctx, before, after)
}

func (b *Backend) Delete(id string) error { return b.core.DeleteSnapshot(b.ctx, id) }
func (b *Backend) Import(reader io.Reader) (snapshot.Snapshot, error) {
	return b.core.Import(b.ctx, reader)
}

func (b *Backend) Export(id string, writer io.Writer) error {
	return b.core.Export(b.ctx, id, writer)
}

func (b *Backend) OpenDemo() (snapshot.Snapshot, error) {
	fixture, err := demo.Snapshot()
	if err != nil {
		return fixture, err
	}
	existing, err := b.Load(fixture.ID)
	if err == nil {
		return checkedDemo(existing)
	}
	var apiErr *service.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "not_found" {
		return fixture, err
	}
	if err = b.core.Store.Save(b.ctx, fixture); err != nil {
		// Two windows can request the demo at once. Preserve the one saved by the other window.
		if existing, loadErr := b.Load(fixture.ID); loadErr == nil {
			return checkedDemo(existing)
		}
	}
	return fixture, err
}

func checkedDemo(s snapshot.Snapshot) (snapshot.Snapshot, error) {
	if !s.Synthetic {
		return snapshot.Snapshot{}, fmt.Errorf("demo snapshot ID is already in use")
	}
	return s, nil
}

func (b *Backend) Query(snapshotID, mode, source, target string, query graph.Query) (graph.Walk, error) {
	return b.core.Query(b.ctx, snapshotID, mode, source, target, query)
}
