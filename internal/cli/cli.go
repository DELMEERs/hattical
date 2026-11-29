// Package cli adapts Cobra commands to the shared service API.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/service"
	"github.com/DELMEERs/hattical/internal/storage"
	"github.com/spf13/cobra"
	"io"
	"os"
	"runtime"
	"time"
)

const Version = "0.1.0-dev"

func New(out, diagnostics io.Writer) *cobra.Command {
	var database, sid, text, kind string
	var jsonOutput, reverse bool
	var depth, limit, offset int
	root := &cobra.Command{Use: "hat", Short: "hattical — See beyond the surface.", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(out)
	root.SetErr(diagnostics)
	f := root.PersistentFlags()
	f.StringVar(&database, "db", "", "SQLite database path (default: XDG data directory)")
	f.StringVar(&sid, "snapshot", "", "Snapshot ID (default: latest)")
	f.BoolVar(&jsonOutput, "json", false, "Emit JSON")
	f.IntVar(&depth, "depth", 3, "Traversal depth (0..32)")
	f.IntVar(&limit, "limit", 100, "Result limit (1..1000 for pages, 1..10000 for queries)")
	f.IntVar(&offset, "offset", 0, "Page offset")
	f.StringVar(&text, "search", "", "Node name search")
	f.StringVar(&kind, "type", "", "Node type filter")
	f.BoolVar(&reverse, "reverse", false, "Traverse incoming edges")
	emit := func(v any) error {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		if jsonOutput {
			_, err = fmt.Fprintln(out, string(b))
			return err
		}
		switch x := v.(type) {
		case string:
			_, err = fmt.Fprintln(out, x)
		case []graph.Node:
			for _, n := range x {
				if _, err = fmt.Fprintf(out, "%s\t%s\t%s\n", n.ID, n.Type, n.Name); err != nil {
					return err
				}
			}
		default:
			_, err = fmt.Fprintln(out, string(b))
		}
		return err
	}
	with := func(fn func(context.Context, *service.Service, []string) (any, error)) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) (err error) {
			path := database
			if path == "" {
				path, err = storage.DefaultPath()
				if err != nil {
					return err
				}
			}
			store, err := storage.Open(path)
			if err != nil {
				return service.Wrap(err)
			}
			defer func() { err = errors.Join(err, store.Close()) }()
			v, err := fn(cmd.Context(), service.New(store), args)
			if err != nil {
				return err
			}
			return emit(v)
		}
	}
	add := func(parent *cobra.Command, use, short string, n int, fn func(context.Context, *service.Service, []string) (any, error)) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(n), RunE: with(fn)}
		parent.AddCommand(cmd)
		return cmd
	}
	root.AddCommand(&cobra.Command{Use: "version", Short: "Show version", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error {
		if jsonOutput {
			return emit(map[string]string{"name": "hattical", "version": Version, "api_version": service.APIVersion})
		}
		return emit("hattical " + Version)
	}})
	root.AddCommand(&cobra.Command{Use: "doctor", Short: "Report local capabilities without collecting system data", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error {
		path, err := storage.DefaultPath()
		if err != nil {
			return err
		}
		return emit(map[string]any{"os": runtime.GOOS, "go": runtime.Version(), "system_supported": runtime.GOOS == "linux", "default_database": path, "online_default": false})
	}})
	scan := &cobra.Command{Use: "scan", Short: "Collect local read-only observations"}
	root.AddCommand(scan)
	var resolveCached bool
	var project string
	var timeout time.Duration
	runScan := func(system bool, projectArg bool) func(context.Context, *service.Service, []string) (any, error) {
		return func(ctx context.Context, s *service.Service, a []string) (any, error) {
			p := ""
			if projectArg {
				p = a[0]
			} else if system {
				p = project
			}
			v, e := s.Scan(ctx, service.ScanRequest{System: system, Project: p, Timeout: timeout, ResolveCached: resolveCached}, func(p service.Progress) {
				for _, d := range p.Diagnostics {
					fmt.Fprintf(diagnostics, "%s: %s: %s\n", d.Collector, d.Code, d.Message)
				}
			})
			if e != nil {
				return nil, e
			}
			return map[string]any{"snapshot_id": v.ID, "complete": v.Complete, "nodes": len(v.Graph.Nodes), "edges": len(v.Graph.Edges)}, nil
		}
	}
	add(scan, "system", "Observe Linux processes, binaries and sockets", 0, runScan(true, false))
	add(scan, "project PATH", "Read a Go project's manifests without fetching dependencies", 1, runScan(false, true))
	hybrid := add(scan, "hybrid", "Combine system observations and an explicitly selected project", 0, runScan(true, false))
	hybrid.Flags().StringVar(&project, "project", "", "Go project directory")
	scan.PersistentFlags().BoolVar(&resolveCached, "resolve-cached", false, "Resolve selected module versions using the local Go toolchain and cache; network disabled")
	scan.PersistentFlags().DurationVar(&timeout, "timeout", 30*time.Second, "Collection timeout (max 5m)")
	add(root, "map", "List and filter graph nodes", 0, func(ctx context.Context, s *service.Service, _ []string) (any, error) {
		return s.Nodes(ctx, sid, text, graph.Kind(kind), offset, limit)
	})
	add(root, "inspect NODE_ID", "Inspect a node and its evidence", 1, func(ctx context.Context, s *service.Service, a []string) (any, error) {
		return s.Inspect(ctx, sid, a[0])
	})
	for _, item := range []struct {
		use, mode, short string
		n                int
	}{{"xray NODE_ID", "expand", "Expand neighboring nodes", 1}, {"trace SOURCE_ID TARGET_ID", "trace", "Find a directed evidence-backed shortest path", 2}, {"impact NODE_ID", "impact", "Explore potentially affected upstream objects", 1}} {
		item := item
		add(root, item.use, item.short, item.n, func(ctx context.Context, s *service.Service, a []string) (any, error) {
			b := ""
			if len(a) > 1 {
				b = a[1]
			}
			q := graph.Query{Depth: depth, Limit: limit, Reverse: reverse}
			if kind != "" {
				q.Types = []graph.Kind{graph.Kind(kind)}
			}
			return s.Query(ctx, sid, item.mode, a[0], b, q)
		})
	}
	add(root, "explain SOURCE_ID TARGET_ID", "Explain a direct relationship", 2, func(ctx context.Context, s *service.Service, a []string) (any, error) {
		return s.Explain(ctx, sid, a[0], a[1])
	})
	add(root, "evidence EVIDENCE_ID", "Retrieve a provenance record", 1, func(ctx context.Context, s *service.Service, a []string) (any, error) {
		return s.Evidence(ctx, sid, a[0])
	})
	snap := &cobra.Command{Use: "snapshot", Short: "Manage locally stored snapshots"}
	root.AddCommand(snap)
	add(snap, "list", "List snapshots", 0, func(ctx context.Context, s *service.Service, _ []string) (any, error) {
		return s.Snapshots(ctx, offset, limit)
	})
	add(snap, "show SNAPSHOT_ID", "Load a snapshot", 1, func(ctx context.Context, s *service.Service, a []string) (any, error) { return s.Load(ctx, a[0]) })
	add(snap, "delete SNAPSHOT_ID", "Delete exactly the requested snapshot", 1, func(ctx context.Context, s *service.Service, a []string) (any, error) {
		if e := s.DeleteSnapshot(ctx, a[0]); e != nil {
			return nil, e
		}
		return map[string]string{"deleted": a[0]}, nil
	})
	add(root, "diff SNAPSHOT_A SNAPSHOT_B", "Compare observations; removal does not prove disappearance", 2, func(ctx context.Context, s *service.Service, a []string) (any, error) { return s.Diff(ctx, a[0], a[1]) })
	add(root, "import FILE", "Validate and atomically import a JSON snapshot", 1, func(ctx context.Context, s *service.Service, a []string) (v any, err error) {
		f, e := os.Open(a[0])
		if e != nil {
			return nil, e
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		snap, e := s.Import(ctx, f)
		if e != nil {
			return nil, e
		}
		return map[string]string{"snapshot_id": snap.ID}, nil
	})
	var format string
	export := &cobra.Command{Use: "export", Short: "Export a snapshot to stdout", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) (err error) {
		if format != "json" {
			return fmt.Errorf("supported format: json")
		}
		path := database
		if path == "" {
			path, err = storage.DefaultPath()
			if err != nil {
				return err
			}
		}
		store, err := storage.Open(path)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, store.Close()) }()
		return service.New(store).Export(cmd.Context(), sid, out)
	}}
	export.Flags().StringVar(&format, "format", "json", "Export format")
	root.AddCommand(export)
	vulns := &cobra.Command{Use: "vulnerabilities", Short: "Known advisory matches (exploitability unknown)"}
	root.AddCommand(vulns)
	add(vulns, "list", "List known advisory nodes", 0, func(ctx context.Context, s *service.Service, _ []string) (any, error) {
		return s.Nodes(ctx, sid, text, graph.Vulnerability, offset, limit)
	})
	var online bool
	var public []string
	refresh := add(vulns, "refresh", "Query OSV for explicitly allowlisted public module paths", 0, func(ctx context.Context, s *service.Service, _ []string) (any, error) {
		if !online {
			return nil, &service.Error{Code: "invalid_argument", Message: "refresh requires --online; allow public paths with --public-module"}
		}
		v, r, e := s.Refresh(ctx, sid, online, public)
		if e != nil {
			return nil, e
		}
		return map[string]any{"snapshot_id": v.ID, "result": r}, nil
	})
	refresh.Flags().BoolVar(&online, "online", false, "Allow OSV network requests")
	refresh.Flags().StringSliceVar(&public, "public-module", nil, "Exact public module path allowed for disclosure (repeatable)")
	return root
}
func Execute(ctx context.Context, args []string, out, diagnostics io.Writer) int {
	root := New(out, diagnostics)
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		wrapped := service.Wrap(err)
		jsonMode, _ := root.PersistentFlags().GetBool("json")
		if jsonMode {
			json.NewEncoder(diagnostics).Encode(map[string]any{"error": wrapped})
		} else {
			fmt.Fprintln(diagnostics, "hat:", err)
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return 130
		}
		var e *service.Error
		if errors.As(wrapped, &e) && (e.Code == "invalid_argument" || e.Code == "invalid_import") {
			return 2
		}
		return 1
	}
	return 0
}
