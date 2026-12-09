//go:build linux && desktop

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/DELMEERs/hattical/frontend"
	"github.com/DELMEERs/hattical/internal/desktop"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/service"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"github.com/DELMEERs/hattical/internal/storage"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Bridge exposes the desktop API and keeps native file operations behind pickers.
type Bridge struct {
	window  context.Context
	backend *desktop.Backend
}

func (b *Bridge) OpenRepository() {
	runtime.BrowserOpenURL(b.window, "https://github.com/DELMEERs/hattical")
}

func (b *Bridge) SelectProject() (string, error) {
	return runtime.OpenDirectoryDialog(b.window, runtime.OpenDialogOptions{Title: "Выбрать папку Go-проекта"})
}

func (b *Bridge) StartScan(mode, project string, resolveCached bool) (string, error) {
	return b.backend.StartScan(mode, project, resolveCached)
}

func (b *Bridge) ScanStatus(id string) (service.JobStatus, error) {
	return b.backend.ScanStatus(id)
}
func (b *Bridge) CancelScan(id string) error { return b.backend.CancelScan(id) }
func (b *Bridge) Snapshots(offset, limit int) ([]storage.DesktopSummary, error) {
	return b.backend.Snapshots(offset, limit)
}
func (b *Bridge) Load(id string) (snapshot.Snapshot, error) { return b.backend.Load(id) }
func (b *Bridge) OpenDemo() (snapshot.Snapshot, error)      { return b.backend.OpenDemo() }
func (b *Bridge) Delete(id string) error                    { return b.backend.Delete(id) }
func (b *Bridge) Compare(before, after string) (snapshot.Diff, error) {
	return b.backend.Compare(before, after)
}
func (b *Bridge) Query(snapshotID, mode, source, target string, query graph.Query) (graph.Walk, error) {
	return b.backend.Query(snapshotID, mode, source, target, query)
}

func (b *Bridge) ImportSnapshot() (_ *snapshot.Snapshot, err error) {
	path, err := runtime.OpenFileDialog(b.window, runtime.OpenDialogOptions{
		Title:   "Импортировать снимок",
		Filters: []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("a snapshot must be a regular file")
	}
	s, err := b.backend.Import(f)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (b *Bridge) ExportSnapshot(id string) (bool, error) {
	path, err := runtime.SaveFileDialog(b.window, runtime.SaveDialogOptions{
		Title: "Экспортировать снимок", DefaultFilename: "hattical-snapshot.json",
		Filters: []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return false, err
	}
	// Write to a private temporary file and publish it only once fully written.
	f, err := os.CreateTemp(filepath.Dir(path), ".hattical-export-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(b.backend.Export(id, f), f.Close()); err != nil {
		return false, err
	}
	if err := os.Link(f.Name(), path); err != nil {
		return false, fmt.Errorf("could not save snapshot (select a new filename): %w", err)
	}
	return true, nil
}

func run(database string) (err error) {
	assets, err := frontend.Assets()
	if err != nil {
		return err
	}
	if database == "" {
		database, err = storage.DefaultPath()
		if err != nil {
			return err
		}
	}
	store, err := storage.Open(database)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bridge := &Bridge{backend: desktop.New(ctx, store)}
	return wails.Run(&options.App{
		Title: "hattical", Width: 1280, Height: 832, MinWidth: 840, MinHeight: 600,
		AssetServer: &assetserver.Options{Assets: assets},
		OnStartup:   func(ctx context.Context) { bridge.window = ctx },
		OnShutdown:  func(context.Context) { cancel() },
		Bind:        []interface{}{bridge},
	})
}

func main() {
	database := flag.String("db", "", "path to a local SQLite database")
	flag.Parse()
	if err := run(*database); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
