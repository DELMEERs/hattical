// Package cli adapts Cobra commands to the shared service API with a minimalist human-first UI.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/DELMEERs/hattical/internal/demo"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/service"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"github.com/DELMEERs/hattical/internal/storage"
	"github.com/spf13/cobra"
)

var Version = "0.1.0-dev"

type renderResult struct {
	jsonValue any
	blocks    []string
}

func New(out, diagnostics io.Writer) *cobra.Command {
	var database, sid, text, kind string
	var jsonOutput, reverse, noColor, noAnim, verbose bool
	var depth, limit, offset int

	var resolveCached bool
	var project string
	var timeout time.Duration
	var scanSystemFlag bool

	themeFor := func(w io.Writer) Theme {
		return newTheme(w, noColor, jsonOutput)
	}
	animEnabled := func(w io.Writer) bool {
		return !jsonOutput && !noAnim && isTTY(w)
	}

	root := &cobra.Command{
		Use:           "hat",
		Short:         "hattical — See beyond the surface.",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
	}
	root.SetOut(out)
	root.SetErr(diagnostics)

	f := root.PersistentFlags()
	f.StringVar(&database, "db", "", "SQLite database path (default: XDG data directory)")
	f.StringVarP(&sid, "snapshot", "s", "", "Snapshot ID, #prefix, 'latest', or 'prev'")
	f.BoolVar(&jsonOutput, "json", false, "Emit structured JSON")
	f.BoolVar(&noColor, "no-color", false, "Disable ANSI colors")
	f.BoolVar(&noAnim, "no-anim", false, "Disable loading and reveal animations")
	f.BoolVarP(&verbose, "verbose", "v", false, "Show collector diagnostic details")
	f.IntVarP(&depth, "depth", "d", 3, "Traversal depth (0..32)")
	f.IntVarP(&limit, "limit", "n", 100, "Result limit (1..1000 for pages, 1..10000 for queries)")
	f.IntVar(&offset, "offset", 0, "Page offset")
	f.StringVarP(&text, "search", "q", "", "Node name search")
	f.StringVarP(&kind, "type", "t", "", "Node type filter (process, binary, socket, module, project, vuln)")
	f.BoolVarP(&reverse, "reverse", "r", false, "Traverse incoming edges")

	defaultHelp := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if cmd == root && !jsonOutput {
			fmt.Fprint(out, renderHelp(themeFor(out)))
			return
		}
		defaultHelp(cmd, args)
	})

	emit := func(ctx context.Context, res renderResult) error {
		if jsonOutput {
			b, err := json.MarshalIndent(res.jsonValue, "", "  ")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(out, string(b))
			return err
		}
		if len(res.blocks) > 0 {
			return writeBlocks(ctx, out, animEnabled(out), res.blocks)
		}
		if s, ok := res.jsonValue.(string); ok {
			_, err := fmt.Fprintln(out, s)
			return err
		}
		b, err := json.MarshalIndent(res.jsonValue, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, string(b))
		return err
	}

	openStore := func() (*storage.Store, error) {
		path := database
		var err error
		if path == "" {
			path, err = storage.DefaultPath()
			if err != nil {
				return nil, err
			}
		}
		store, err := storage.Open(path)
		if err != nil {
			return nil, service.Wrap(err)
		}
		return store, nil
	}

	with := func(fn func(context.Context, *service.Service, []string) (renderResult, error)) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) (err error) {
			store, err := openStore()
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, store.Close()) }()
			res, err := fn(cmd.Context(), service.New(store), args)
			if err != nil {
				return err
			}
			return emit(cmd.Context(), res)
		}
	}

	executeScan := func(ctx context.Context, s *service.Service, sys bool, projPath string) (renderResult, error) {
		diagTheme := themeFor(diagnostics)
		initialStage := "Observing processes, binaries & sockets"
		if !sys && projPath != "" {
			initialStage = "Reading Go project manifests"
		}
		spin := startSpinner(diagnostics, diagTheme, animEnabled(diagnostics), initialStage)
		defer spin.Stop()

		v, err := s.Scan(ctx, service.ScanRequest{
			System:        sys,
			Project:       projPath,
			Timeout:       timeout,
			ResolveCached: resolveCached,
		}, func(p service.Progress) {
			spin.UpdateStage(friendlyStage(p.Stage), p.Completed, p.Total)
			if jsonOutput {
				for _, d := range p.Diagnostics {
					fmt.Fprintf(diagnostics, "%s: %s: %s\n", d.Collector, d.Code, d.Message)
				}
			}
		})
		if err != nil {
			spin.Stop()
			return renderResult{}, err
		}
		spin.Complete(ctx)

		summaryMap := map[string]any{
			"snapshot_id": v.ID,
			"complete":    v.Complete,
			"nodes":       len(v.Graph.Nodes),
			"edges":       len(v.Graph.Edges),
		}
		if jsonOutput {
			return renderResult{jsonValue: summaryMap}, nil
		}
		return renderResult{
			jsonValue: summaryMap,
			blocks:    renderDashboard(themeFor(out), v, verbose),
		}, nil
	}

	autoScanTargets := func() (sys bool, proj string) {
		hasGoMod := false
		if st, err := os.Lstat("go.mod"); err == nil && st.Mode().IsRegular() {
			hasGoMod = true
		}
		if runtime.GOOS == "linux" {
			if hasGoMod {
				return true, "."
			}
			return true, ""
		}
		if hasGoMod {
			return false, "."
		}
		return true, ""
	}

	// Default zero-arg command: instant smart scan + visual summary.
	root.RunE = with(func(ctx context.Context, s *service.Service, _ []string) (renderResult, error) {
		sys, proj := autoScanTargets()
		return executeScan(ctx, s, sys, proj)
	})

	// version
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Show version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			t := themeFor(out)
			line := "hattical " + Version
			if t.tty {
				line = fmt.Sprintf("  %s %s", t.Brand("✦ hattical"), t.Text(Version))
			}
			return emit(cmd.Context(), renderResult{
				jsonValue: map[string]string{"name": "hattical", "version": Version, "api_version": service.APIVersion},
				blocks:    []string{line},
			})
		},
	})

	// doctor
	root.AddCommand(&cobra.Command{
		Use:   "doctor",
		Short: "Report local capabilities without collecting system data",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := storage.DefaultPath()
			if err != nil {
				return err
			}
			sysOK := runtime.GOOS == "linux"
			return emit(cmd.Context(), renderResult{
				jsonValue: map[string]any{
					"os":               runtime.GOOS,
					"go":               runtime.Version(),
					"system_supported": sysOK,
					"default_database": path,
					"online_default":   false,
				},
				blocks: renderDoctor(themeFor(out), runtime.GOOS, runtime.Version(), sysOK, path),
			})
		},
	})

	// demo — instant offline synthetic walkthrough
	root.AddCommand(&cobra.Command{
		Use:   "demo",
		Short: "Load and display the built-in offline demonstration snapshot",
		Args:  cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *service.Service, _ []string) (renderResult, error) {
			spin := startSpinner(diagnostics, themeFor(diagnostics), animEnabled(diagnostics), "Loading synthetic demonstration")
			defer spin.Stop()

			fixture, err := demo.Snapshot()
			if err != nil {
				return renderResult{}, err
			}
			snap, loadErr := s.Load(ctx, fixture.ID)
			if loadErr != nil {
				var svcErr *service.Error
				if !errors.As(loadErr, &svcErr) || svcErr.Code != "not_found" {
					return renderResult{}, loadErr
				}
				if saveErr := s.Store.Save(ctx, fixture); saveErr != nil {
					if existing, retryErr := s.Load(ctx, fixture.ID); retryErr == nil {
						snap = existing
					} else {
						return renderResult{}, service.Wrap(saveErr)
					}
				} else {
					snap = fixture
				}
			}
			if !snap.Synthetic {
				return renderResult{}, &service.Error{Code: "operation_failed", Message: "demo snapshot ID is already in use"}
			}
			spin.Complete(ctx)
			return renderResult{
				jsonValue: map[string]any{
					"snapshot_id": snap.ID,
					"complete":    snap.Complete,
					"synthetic":   snap.Synthetic,
					"nodes":       len(snap.Graph.Nodes),
					"edges":       len(snap.Graph.Edges),
				},
				blocks: renderDashboard(themeFor(out), snap, verbose),
			}, nil
		}),
	})

	// status — show dashboard of latest/selected snapshot without rescanning
	root.AddCommand(&cobra.Command{
		Use:     "status",
		Aliases: []string{"summary", "overview"},
		Short:   "Show visual summary of the latest or selected snapshot",
		Args:    cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *service.Service, _ []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				sum, err := s.Summary(ctx, resolvedSID)
				return renderResult{jsonValue: sum}, err
			}
			snap, err := s.Load(ctx, resolvedSID)
			if err != nil {
				return renderResult{}, err
			}
			return renderResult{blocks: renderDashboard(themeFor(out), snap, verbose)}, nil
		}),
	})

	// scan [path] + subcommands (system, project, hybrid)
	scan := &cobra.Command{
		Use:   "scan [PATH]",
		Short: "Collect local read-only observations",
		Args:  cobra.MaximumNArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, args []string) (renderResult, error) {
			if len(args) == 1 {
				return executeScan(ctx, s, scanSystemFlag, args[0])
			}
			sys, proj := autoScanTargets()
			return executeScan(ctx, s, sys, proj)
		}),
	}
	scan.Flags().BoolVar(&scanSystemFlag, "system", false, "Include Linux system observations when scanning a project path")
	scan.PersistentFlags().BoolVar(&resolveCached, "resolve-cached", false, "Resolve module versions using local Go cache only (network disabled)")
	scan.PersistentFlags().DurationVar(&timeout, "timeout", 30*time.Second, "Collection timeout (max 5m)")
	root.AddCommand(scan)

	scan.AddCommand(&cobra.Command{
		Use:   "system",
		Short: "Observe Linux processes, binaries and sockets",
		Args:  cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *service.Service, _ []string) (renderResult, error) {
			return executeScan(ctx, s, true, "")
		}),
	})
	scan.AddCommand(&cobra.Command{
		Use:   "project PATH",
		Short: "Read a Go project's manifests without fetching dependencies",
		Args:  cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			return executeScan(ctx, s, false, a[0])
		}),
	})
	hybrid := &cobra.Command{
		Use:   "hybrid [PATH]",
		Short: "Combine system observations and an explicitly selected project",
		Args:  cobra.MaximumNArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			p := project
			if len(a) == 1 && p == "" {
				p = a[0]
			}
			return executeScan(ctx, s, true, p)
		}),
	}
	hybrid.Flags().StringVar(&project, "project", "", "Go project directory")
	scan.AddCommand(hybrid)

	// map [query]
	root.AddCommand(&cobra.Command{
		Use:     "map [QUERY]",
		Aliases: []string{"ls", "list", "find"},
		Short:   "List and filter graph nodes",
		Args:    cobra.MaximumNArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			effKind := normalizeKind(kind)
			effText := text
			if len(a) == 1 {
				if effKind == "" && effText == "" {
					if k, ok := matchKindWord(a[0]); ok {
						effKind = k
					} else {
						effText = a[0]
					}
				} else if effText == "" {
					effText = a[0]
				}
			}
			nodes, err := s.Nodes(ctx, resolvedSID, effText, effKind, offset, limit)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: nodes}, nil
			}
			total := len(nodes)
			if g, gErr := s.Graph(ctx, resolvedSID); gErr == nil {
				if all, sErr := g.Search(effText, effKind, 0, 1000); sErr == nil {
					total = len(all)
				}
			}
			return renderResult{
				jsonValue: nodes,
				blocks:    renderNodes(themeFor(out), nodes, total, effKind, effText),
			}, nil
		}),
	})

	// inspect <target>
	root.AddCommand(&cobra.Command{
		Use:     "inspect TARGET",
		Aliases: []string{"show", "info"},
		Short:   "Inspect a node, its connections and its evidence",
		Args:    cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			g, err := s.Graph(ctx, resolvedSID)
			if err != nil {
				return renderResult{}, err
			}
			nodeID, err := resolveNodeID(g, a[0])
			if err != nil {
				return renderResult{}, err
			}
			ins, err := s.Inspect(ctx, resolvedSID, nodeID)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: ins}, nil
			}
			return renderResult{
				jsonValue: ins,
				blocks:    renderInspection(themeFor(out), g, ins),
			}, nil
		}),
	})

	// xray <target>
	root.AddCommand(&cobra.Command{
		Use:     "xray TARGET",
		Aliases: []string{"tree"},
		Short:   "Expand neighboring nodes as a visual tree",
		Args:    cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			g, err := s.Graph(ctx, resolvedSID)
			if err != nil {
				return renderResult{}, err
			}
			nodeID, err := resolveNodeID(g, a[0])
			if err != nil {
				return renderResult{}, err
			}
			q := graph.Query{Depth: depth, Limit: limit, Reverse: reverse}
			if kind != "" {
				q.Types = []graph.Kind{normalizeKind(kind)}
			}
			walk, err := s.Query(ctx, resolvedSID, "expand", nodeID, "", q)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: walk}, nil
			}
			return renderResult{
				jsonValue: walk,
				blocks:    renderTree(themeFor(out), nodeID, walk, reverse, "X-Ray", ""),
			}, nil
		}),
	})

	// trace <source> <target>
	root.AddCommand(&cobra.Command{
		Use:     "trace SOURCE TARGET",
		Aliases: []string{"path"},
		Short:   "Find a directed evidence-backed shortest path",
		Args:    cobra.ExactArgs(2),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			g, err := s.Graph(ctx, resolvedSID)
			if err != nil {
				return renderResult{}, err
			}
			fromID, err := resolveNodeID(g, a[0])
			if err != nil {
				return renderResult{}, err
			}
			toID, err := resolveNodeID(g, a[1])
			if err != nil {
				return renderResult{}, err
			}
			q := graph.Query{Depth: depth, Limit: limit, Reverse: reverse}
			if kind != "" {
				q.Types = []graph.Kind{normalizeKind(kind)}
			}
			walk, err := s.Query(ctx, resolvedSID, "trace", fromID, toID, q)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: walk}, nil
			}
			fromNode, _ := g.Node(fromID)
			toNode, _ := g.Node(toID)
			return renderResult{
				jsonValue: walk,
				blocks:    renderTrace(themeFor(out), fromNode, toNode, walk, depth),
			}, nil
		}),
	})

	// impact <target>
	root.AddCommand(&cobra.Command{
		Use:     "impact TARGET",
		Aliases: []string{"who"},
		Short:   "Explore potentially affected upstream objects",
		Args:    cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			g, err := s.Graph(ctx, resolvedSID)
			if err != nil {
				return renderResult{}, err
			}
			nodeID, err := resolveNodeID(g, a[0])
			if err != nil {
				return renderResult{}, err
			}
			q := graph.Query{Depth: depth, Limit: limit, Reverse: reverse}
			if kind != "" {
				q.Types = []graph.Kind{normalizeKind(kind)}
			}
			walk, err := s.Query(ctx, resolvedSID, "impact", nodeID, "", q)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: walk}, nil
			}
			return renderResult{
				jsonValue: walk,
				blocks:    renderTree(themeFor(out), nodeID, walk, true, "Impact", "Note: upstream links show structural correlation, not proven exploitability."),
			}, nil
		}),
	})

	// explain <source> <target>
	root.AddCommand(&cobra.Command{
		Use:     "explain SOURCE TARGET",
		Aliases: []string{"why"},
		Short:   "Explain a direct relationship and its evidence",
		Args:    cobra.ExactArgs(2),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			g, err := s.Graph(ctx, resolvedSID)
			if err != nil {
				return renderResult{}, err
			}
			fromID, err := resolveNodeID(g, a[0])
			if err != nil {
				return renderResult{}, err
			}
			toID, err := resolveNodeID(g, a[1])
			if err != nil {
				return renderResult{}, err
			}
			exp, err := s.Explain(ctx, resolvedSID, fromID, toID)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: exp}, nil
			}
			fromNode, _ := g.Node(fromID)
			toNode, _ := g.Node(toID)
			return renderResult{
				jsonValue: exp,
				blocks:    renderExplanation(themeFor(out), fromNode, toNode, exp),
			}, nil
		}),
	})

	// evidence <id>
	root.AddCommand(&cobra.Command{
		Use:   "evidence EVIDENCE_ID",
		Short: "Retrieve a provenance record",
		Args:  cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			evID := resolveEvidenceID(ctx, s, resolvedSID, a[0])
			rec, err := s.Evidence(ctx, resolvedSID, evID)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: rec}, nil
			}
			return renderResult{
				jsonValue: rec,
				blocks:    renderEvidence(themeFor(out), rec),
			}, nil
		}),
	})

	// snapshot & history
	listSnapshotsFn := with(func(ctx context.Context, s *service.Service, _ []string) (renderResult, error) {
		if jsonOutput {
			rows, err := s.Snapshots(ctx, offset, limit)
			return renderResult{jsonValue: rows}, err
		}
		rows, err := s.Store.ListDesktop(ctx, offset, limit)
		if err != nil {
			return renderResult{}, service.Wrap(err)
		}
		return renderResult{blocks: renderSnapshots(themeFor(out), rows)}, nil
	})

	snap := &cobra.Command{
		Use:     "snapshot",
		Aliases: []string{"snapshots"},
		Short:   "Manage locally stored snapshots",
		Args:    cobra.NoArgs,
		RunE:    listSnapshotsFn,
	}
	root.AddCommand(snap)
	snap.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List snapshots",
		Args:  cobra.NoArgs,
		RunE:  listSnapshotsFn,
	})
	snap.AddCommand(&cobra.Command{
		Use:   "show SNAPSHOT",
		Short: "Load and display a snapshot",
		Args:  cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			id, err := resolveSnapshotID(ctx, s, a[0])
			if err != nil {
				return renderResult{}, err
			}
			v, err := s.Load(ctx, id)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				return renderResult{jsonValue: v}, nil
			}
			return renderResult{
				jsonValue: v,
				blocks:    renderDashboard(themeFor(out), v, verbose),
			}, nil
		}),
	})
	snap.AddCommand(&cobra.Command{
		Use:     "delete SNAPSHOT",
		Aliases: []string{"rm"},
		Short:   "Delete the requested snapshot",
		Args:    cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			id, err := resolveSnapshotID(ctx, s, a[0])
			if err != nil {
				return renderResult{}, err
			}
			if id == "" {
				return renderResult{}, &service.Error{Code: "invalid_argument", Message: "explicit snapshot ID required for delete"}
			}
			if e := s.DeleteSnapshot(ctx, id); e != nil {
				return renderResult{}, e
			}
			t := themeFor(out)
			return renderResult{
				jsonValue: map[string]string{"deleted": id},
				blocks:    []string{fmt.Sprintf("  %s Deleted snapshot %s", t.Good("✓"), t.Strong(shortID(id)))},
			}, nil
		}),
	})

	root.AddCommand(&cobra.Command{
		Use:   "history",
		Short: "List saved local snapshots",
		Args:  cobra.NoArgs,
		RunE:  listSnapshotsFn,
	})

	// diff [A] [B]
	root.AddCommand(&cobra.Command{
		Use:   "diff [SNAPSHOT_A] [SNAPSHOT_B]",
		Short: "Compare two snapshots (defaults to previous vs latest)",
		Args:  cobra.MaximumNArgs(2),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (renderResult, error) {
			idA, idB, err := resolveDiffSnapshots(ctx, s, a)
			if err != nil {
				return renderResult{}, err
			}
			if jsonOutput {
				d, err := s.Diff(ctx, idA, idB)
				return renderResult{jsonValue: d}, err
			}
			snapA, err := s.Load(ctx, idA)
			if err != nil {
				return renderResult{}, err
			}
			snapB, err := s.Load(ctx, idB)
			if err != nil {
				return renderResult{}, err
			}
			d := snapshot.Compare(snapA, snapB)
			return renderResult{
				jsonValue: d,
				blocks:    renderDiff(themeFor(out), snapA, snapB, d),
			}, nil
		}),
	})

	// import <file>
	root.AddCommand(&cobra.Command{
		Use:   "import FILE",
		Short: "Validate and atomically import a JSON snapshot",
		Args:  cobra.ExactArgs(1),
		RunE: with(func(ctx context.Context, s *service.Service, a []string) (res renderResult, err error) {
			spin := startSpinner(diagnostics, themeFor(diagnostics), animEnabled(diagnostics), "Validating & importing snapshot")
			defer spin.Stop()

			file, e := os.Open(a[0])
			if e != nil {
				return renderResult{}, e
			}
			defer func() { err = errors.Join(err, file.Close()) }()
			imported, e := s.Import(ctx, file)
			if e != nil {
				return renderResult{}, e
			}
			spin.Complete(ctx)
			t := themeFor(out)
			return renderResult{
				jsonValue: map[string]string{"snapshot_id": imported.ID},
				blocks: []string{fmt.Sprintf("  %s Imported %s  %s",
					t.Good("✓"),
					t.Strong(shortID(imported.ID)),
					t.Muted(fmt.Sprintf("(%d nodes · %d links)", len(imported.Graph.Nodes), len(imported.Graph.Edges))),
				)},
			}, nil
		}),
	})

	// export
	var format string
	export := &cobra.Command{
		Use:   "export",
		Short: "Export a snapshot as JSON to stdout",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			if format != "json" {
				return fmt.Errorf("supported format: json")
			}
			store, err := openStore()
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, store.Close()) }()
			svc := service.New(store)
			resolvedSID, err := resolveSnapshotID(cmd.Context(), svc, sid)
			if err != nil {
				return err
			}
			return svc.Export(cmd.Context(), resolvedSID, out)
		},
	}
	export.Flags().StringVar(&format, "format", "json", "Export format")
	root.AddCommand(export)

	// vulnerabilities / vulns
	listVulnsFn := with(func(ctx context.Context, s *service.Service, _ []string) (renderResult, error) {
		resolvedSID, err := resolveSnapshotID(ctx, s, sid)
		if err != nil {
			return renderResult{}, err
		}
		nodes, err := s.Nodes(ctx, resolvedSID, text, graph.Vulnerability, offset, limit)
		if err != nil {
			return renderResult{}, err
		}
		if jsonOutput {
			return renderResult{jsonValue: nodes}, nil
		}
		g, _ := s.Graph(ctx, resolvedSID)
		return renderResult{
			jsonValue: nodes,
			blocks:    renderVulnerabilities(themeFor(out), g, nodes),
		}, nil
	})

	vulns := &cobra.Command{
		Use:     "vulnerabilities",
		Aliases: []string{"vulns", "vuln", "advisories"},
		Short:   "Known advisory matches (exploitability unknown)",
		Args:    cobra.NoArgs,
		RunE:    listVulnsFn,
	}
	root.AddCommand(vulns)
	vulns.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List known advisory nodes",
		Args:  cobra.NoArgs,
		RunE:  listVulnsFn,
	})

	var online bool
	var public []string
	refresh := &cobra.Command{
		Use:     "refresh",
		Aliases: []string{"check"},
		Short:   "Query OSV for explicitly allowlisted public module paths",
		Args:    cobra.NoArgs,
		RunE: with(func(ctx context.Context, s *service.Service, _ []string) (renderResult, error) {
			if !online {
				return renderResult{}, &service.Error{
					Code:    "invalid_argument",
					Message: "refresh requires --online; allow public paths with --public-module",
				}
			}
			resolvedSID, err := resolveSnapshotID(ctx, s, sid)
			if err != nil {
				return renderResult{}, err
			}
			spin := startSpinner(diagnostics, themeFor(diagnostics), animEnabled(diagnostics), "Checking OSV advisory database")
			defer spin.Stop()

			v, r, e := s.Refresh(ctx, resolvedSID, online, public)
			if e != nil {
				return renderResult{}, e
			}
			spin.Complete(ctx)
			return renderResult{
				jsonValue: map[string]any{"snapshot_id": v.ID, "result": r},
				blocks:    renderRefreshResult(themeFor(out), v, r),
			}, nil
		}),
	}
	refresh.Flags().BoolVar(&online, "online", false, "Allow OSV network requests")
	refresh.Flags().StringSliceVar(&public, "public-module", nil, "Exact public module path allowed for disclosure (repeatable)")
	vulns.AddCommand(refresh)

	return root
}

func normalizeKind(raw string) graph.Kind {
	if raw == "" {
		return ""
	}
	if k, ok := matchKindWord(raw); ok {
		return k
	}
	return graph.Kind(strings.ToLower(strings.TrimSpace(raw)))
}

func matchKindWord(raw string) (graph.Kind, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "host", "hosts":
		return graph.Host, true
	case "process", "processes", "proc", "procs":
		return graph.Process, true
	case "binary", "binaries", "bin", "bins":
		return graph.Binary, true
	case "connection", "connections", "socket", "sockets", "net":
		return graph.Connection, true
	case "endpoint", "endpoints":
		return graph.Endpoint, true
	case "project", "projects":
		return graph.Project, true
	case "module", "modules", "mod", "mods", "dep", "deps":
		return graph.Module, true
	case "vulnerability", "vulnerabilities", "vuln", "vulns", "advisory", "advisories":
		return graph.Vulnerability, true
	default:
		return "", false
	}
}

func resolveEvidenceID(ctx context.Context, s *service.Service, sid, query string) string {
	q := strings.TrimSpace(query)
	g, err := s.Graph(ctx, sid)
	if err != nil {
		return q
	}
	if _, ok := g.Evidence(q); ok {
		return q
	}
	clean := strings.ToLower(strings.TrimPrefix(q, "#"))
	var matches []evidence.Evidence
	for _, rec := range g.Document().Evidence {
		idLower := strings.ToLower(rec.ID)
		if strings.HasPrefix(idLower, clean) || strings.HasPrefix(strings.TrimPrefix(idLower, "evidence:"), clean) {
			matches = append(matches, rec)
		}
	}
	if len(matches) == 1 {
		return matches[0].ID
	}
	return q
}

func Execute(ctx context.Context, args []string, out, diagnostics io.Writer) int {
	root := New(out, diagnostics)
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		wrapped := service.Wrap(err)
		jsonMode, _ := root.PersistentFlags().GetBool("json")
		noColor, _ := root.PersistentFlags().GetBool("no-color")
		if jsonMode {
			json.NewEncoder(diagnostics).Encode(map[string]any{"error": wrapped})
		} else {
			fmt.Fprintln(diagnostics, renderError(newTheme(diagnostics, noColor, false), err))
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return 130
		}
		var amb *AmbiguousNodeError
		if errors.As(err, &amb) {
			return 2
		}
		var e *service.Error
		if errors.As(wrapped, &e) && (e.Code == "invalid_argument" || e.Code == "invalid_import") {
			return 2
		}
		return 1
	}
	return 0
}
