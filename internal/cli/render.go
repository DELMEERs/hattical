package cli

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/security"
	"github.com/DELMEERs/hattical/internal/service"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"github.com/DELMEERs/hattical/internal/storage"
	"github.com/DELMEERs/hattical/internal/xray"
)

func renderDashboard(t Theme, snap snapshot.Snapshot, verbose bool) []string {
	now := time.Now()
	byID := make(map[string]graph.Node, len(snap.Graph.Nodes))
	counts := map[graph.Kind]int{}
	var hosts, projects, processes, connections, vulns []graph.Node

	for _, n := range snap.Graph.Nodes {
		byID[n.ID] = n
		counts[n.Type]++
		switch n.Type {
		case graph.Host:
			hosts = append(hosts, n)
		case graph.Project:
			projects = append(projects, n)
		case graph.Process:
			processes = append(processes, n)
		case graph.Connection:
			connections = append(connections, n)
		case graph.Vulnerability:
			vulns = append(vulns, n)
		}
	}

	procBinary := map[string]graph.Node{}
	binaryMods := map[string]int{}
	projDirect := map[string]int{}
	projIndirect := map[string]int{}
	connProc := map[string]graph.Node{}
	connEndpoint := map[string]graph.Node{}
	vulnModules := map[string][]graph.Node{}
	procSockets := map[string]int{}

	for _, e := range snap.Graph.Edges {
		switch e.Type {
		case graph.Executes:
			if bin, ok := byID[e.Target]; ok {
				procBinary[e.Source] = bin
			}
		case graph.ContainsModule:
			if src, ok := byID[e.Source]; ok && src.Type == graph.Binary {
				binaryMods[e.Source]++
			}
		case graph.DependsOn:
			if src, ok := byID[e.Source]; ok && src.Type == graph.Project {
				if e.Metadata.Indirect {
					projIndirect[e.Source]++
				} else {
					projDirect[e.Source]++
				}
			}
		case graph.Opens:
			if p, ok := byID[e.Source]; ok {
				connProc[e.Target] = p
				procSockets[e.Source]++
			}
		case graph.ConnectsTo:
			if ep, ok := byID[e.Target]; ok {
				connEndpoint[e.Source] = ep
			}
		case graph.AffectedBy:
			if mod, ok := byID[e.Source]; ok {
				vulnModules[e.Target] = append(vulnModules[e.Target], mod)
			}
		}
	}

	var blocks []string

	// 1. Top header bar
	subject := "local snapshot"
	if len(hosts) > 0 {
		subject = sanitize(hosts[0].Name)
		if len(projects) > 0 {
			subject += " + " + sanitize(projects[0].Name)
		}
	} else if len(projects) > 0 {
		subject = sanitize(projects[0].Name)
	}

	statusBadge := t.Good("● ready")
	if snap.Synthetic {
		statusBadge = t.Warm("✦ demo")
	} else if !snap.Complete {
		statusBadge = t.Warm("◐ partial")
	}

	dur := snap.FinishedAt.Sub(snap.StartedAt)
	timeTag := formatAge(snap.FinishedAt, now)
	if dur >= 0 && dur < 5*time.Minute && now.Sub(snap.FinishedAt) < 5*time.Second {
		if dur < 100*time.Millisecond {
			ms := max(1, int(dur.Milliseconds()))
			timeTag = fmt.Sprintf("%dms", ms)
		} else {
			timeTag = fmt.Sprintf("%.1fs", dur.Seconds())
		}
	}

	header := fmt.Sprintf("\n  %s  %s  %s  %s  %s  %s\n  %s",
		t.Brand("✦ hattical"),
		t.Strong(truncate(subject, 34)),
		t.Dim("·"),
		t.Muted(shortID(snap.ID)),
		statusBadge,
		t.Dim(timeTag),
		t.Rule(min(t.width-4, 72)),
	)
	blocks = append(blocks, header)

	// 2. Clean overview metric strip
	pills := []string{}
	addMetric := func(n int, singular, plural string, highlight bool) {
		if n == 0 && singular != "advisory" {
			return
		}
		label := plural
		if n == 1 {
			label = singular
		}
		numStr := fmt.Sprintf("%d", n)
		if highlight && n > 0 {
			pills = append(pills, t.Danger(numStr)+" "+t.DangerSoft(label))
		} else if n > 0 {
			pills = append(pills, t.Strong(numStr)+" "+t.Muted(label))
		} else {
			pills = append(pills, t.Good("0")+" "+t.Muted(label))
		}
	}
	addMetric(counts[graph.Process], "process", "processes", false)
	addMetric(counts[graph.Binary], "binary", "binaries", false)
	addMetric(counts[graph.Connection], "socket", "sockets", false)
	addMetric(counts[graph.Project], "project", "projects", false)
	addMetric(counts[graph.Module], "module", "modules", false)
	addMetric(counts[graph.Vulnerability], "advisory", "advisories", true)

	if len(pills) > 0 {
		blocks = append(blocks, "  "+strings.Join(pills, "   "))
	}

	// 3. Advisories (surface immediately if any exist)
	if len(vulns) > 0 {
		var sb strings.Builder
		sb.WriteString("\n  " + t.Danger("▲ Advisories") + "  " + t.Dim("known matches · reachability not proven"))
		for i, v := range vulns {
			if i >= 6 {
				sb.WriteString(fmt.Sprintf("\n    %s", t.Muted(fmt.Sprintf("+%d more  →  hat vulns", len(vulns)-6))))
				break
			}
			mods := vulnModules[v.ID]
			modText := ""
			if len(mods) > 0 {
				m := mods[0]
				ver := ""
				if m.Metadata.Version != "" {
					ver = " " + sanitize(m.Metadata.Version)
				}
				modText = sanitize(m.Name) + ver
				if len(mods) > 1 {
					modText += fmt.Sprintf(" (+%d)", len(mods)-1)
				}
			}
			sb.WriteString(fmt.Sprintf("\n    %s %s %s %s",
				t.Danger("▲"),
				padRight(t.Strong(truncate(v.Name, 20)), 20),
				t.Dim("◂"),
				t.Text(truncate(modText, 44)),
			))
		}
		blocks = append(blocks, sb.String())
	}

	// 4. Go Project summary (if present)
	if len(projects) > 0 {
		var sb strings.Builder
		sb.WriteString("\n  " + t.WarmBold("▣ Project"))
		for _, p := range projects {
			direct := projDirect[p.ID]
			indirect := projIndirect[p.ID]
			depSummary := fmt.Sprintf("%d direct", direct)
			if indirect > 0 {
				depSummary += fmt.Sprintf(" · %d indirect", indirect)
			}
			if direct+indirect == 1 {
				depSummary += " module"
			} else {
				depSummary += " modules"
			}
			if direct == 0 && indirect == 0 {
				depSummary = "no external modules"
			}
			sb.WriteString(fmt.Sprintf("\n    %s   %s",
				t.Strong(sanitize(p.Name)),
				t.Muted(depSummary),
			))
			if p.Metadata.Path != "" {
				sb.WriteString(fmt.Sprintf("\n    %s", t.Dim(truncateMiddle(p.Metadata.Path, 66))))
			}
		}
		blocks = append(blocks, sb.String())
	}

	// 5. Active Network (cleanly correlated with process names)
	if len(connections) > 0 {
		type netRow struct {
			procName string
			pid      int
			proto    string
			target   string
			outbound bool
		}
		var rows []netRow
		seen := map[string]bool{}
		for _, c := range connections {
			ep, hasEP := connEndpoint[c.ID]
			p, hasProc := connProc[c.ID]
			target := ""
			outbound := false
			if hasEP {
				target = sanitize(ep.Name)
				outbound = true
			} else if c.Metadata.Remote != "" && !strings.HasSuffix(c.Metadata.Remote, ":0") {
				target = sanitize(c.Metadata.Remote)
				outbound = true
			} else if c.Metadata.Local != "" {
				target = "listen " + sanitize(c.Metadata.Local)
			} else {
				target = sanitize(c.Name)
			}
			pName := "system"
			pid := 0
			if hasProc {
				pName = sanitize(p.Name)
				pid = p.Metadata.PID
			}
			key := fmt.Sprintf("%s:%d:%s:%s", pName, pid, c.Metadata.Protocol, target)
			if seen[key] {
				continue
			}
			seen[key] = true
			rows = append(rows, netRow{procName: pName, pid: pid, proto: sanitize(c.Metadata.Protocol), target: target, outbound: outbound})
		}
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].outbound != rows[j].outbound {
				return rows[i].outbound
			}
			if (rows[i].pid > 0) != (rows[j].pid > 0) {
				return rows[i].pid > 0
			}
			return rows[i].procName < rows[j].procName
		})

		if len(rows) > 0 {
			var sb strings.Builder
			sb.WriteString("\n  " + t.Info("⇄ Network"))
			limit := min(5, len(rows))
			for i := 0; i < limit; i++ {
				r := rows[i]
				who := r.procName
				if r.pid > 0 {
					who = fmt.Sprintf("%s (%d)", truncate(r.procName, 15), r.pid)
				}
				proto := ""
				if r.proto != "" {
					proto = "  " + t.Dim(r.proto)
				}
				sb.WriteString(fmt.Sprintf("\n    %s %s %s  %s%s",
					t.KindIcon(graph.Connection),
					padRight(t.Text(who), 23),
					t.Dim("──▸"),
					t.Info(truncate(r.target, 34)),
					proto,
				))
			}
			if len(rows) > limit {
				sb.WriteString(fmt.Sprintf("\n    %s", t.Dim(fmt.Sprintf("+%d more sockets  →  hat map connections", len(rows)-limit))))
			}
			blocks = append(blocks, sb.String())
		}
	}

	// 6. Notable Processes (prioritizing Go binaries & networked processes)
	if len(processes) > 0 {
		sorted := append([]graph.Node{}, processes...)
		score := func(p graph.Node) int {
			s := 0
			if bin, ok := procBinary[p.ID]; ok {
				s += 10
				if binaryMods[bin.ID] > 0 {
					s += 100 + min(binaryMods[bin.ID], 50)
				}
			}
			if procSockets[p.ID] > 0 {
				s += 30
			}
			return s
		}
		sort.SliceStable(sorted, func(i, j int) bool {
			si, sj := score(sorted[i]), score(sorted[j])
			if si != sj {
				return si > sj
			}
			return sorted[i].Metadata.PID < sorted[j].Metadata.PID
		})

		var sb strings.Builder
		sb.WriteString("\n  " + t.GoodBold("● Processes"))
		limit := min(6, len(sorted))
		for i := 0; i < limit; i++ {
			p := sorted[i]
			pidCol := ""
			if p.Metadata.PID > 0 {
				pidCol = fmt.Sprintf("pid %-6d", p.Metadata.PID)
			}
			extra := ""
			if bin, ok := procBinary[p.ID]; ok {
				mods := binaryMods[bin.ID]
				if mods > 0 {
					modWord := "Go modules"
					if mods == 1 {
						modWord = "Go module"
					}
					extra = fmt.Sprintf("%s %s %s", t.Warm("◆"), t.Text(truncate(bin.Name, 20)), t.Warm(fmt.Sprintf("(%d %s)", mods, modWord)))
				} else if bin.Metadata.Path != "" {
					extra = t.Dim(truncateMiddle(bin.Metadata.Path, 38))
				} else {
					extra = t.Warm("◆ ") + t.Muted(sanitize(bin.Name))
				}
			}
			if pidCol != "" {
				sb.WriteString(fmt.Sprintf("\n    %s %s %s  %s",
					t.KindIcon(graph.Process),
					padRight(t.Text(truncate(p.Name, 20)), 20),
					t.Dim(pidCol),
					extra,
				))
			} else {
				sb.WriteString(fmt.Sprintf("\n    %s %s %s",
					t.KindIcon(graph.Process),
					padRight(t.Text(truncate(p.Name, 22)), 22),
					extra,
				))
			}
		}
		if len(sorted) > limit {
			sb.WriteString(fmt.Sprintf("\n    %s", t.Dim(fmt.Sprintf("+%d more processes  →  hat map processes", len(sorted)-limit))))
		}
		blocks = append(blocks, sb.String())
	}

	// 7. Quiet diagnostic summary & minimalist next-step footer
	var diags []collector.Diagnostic
	for _, r := range snap.Collectors {
		diags = append(diags, r.Diagnostics...)
	}
	var footer strings.Builder
	footer.WriteString("\n  " + t.Rule(min(t.width-4, 72)))
	if len(diags) > 0 {
		if verbose {
			grouped := map[string]int{}
			order := []string{}
			for _, d := range diags {
				key := sanitize(d.Collector + " · " + d.Code + ": " + d.Message)
				if grouped[key] == 0 {
					order = append(order, key)
				}
				grouped[key]++
			}
			footer.WriteString(fmt.Sprintf("\n  %s %s", t.Warm("◐"), t.Muted(fmt.Sprintf("Collector notes (%d):", len(diags)))))
			for i, k := range order {
				if i >= 12 {
					footer.WriteString(fmt.Sprintf("\n    %s", t.Dim(fmt.Sprintf("+%d more note types", len(order)-12))))
					break
				}
				cnt := ""
				if grouped[k] > 1 {
					cnt = fmt.Sprintf(" (×%d)", grouped[k])
				}
				footer.WriteString(fmt.Sprintf("\n    %s %s%s", t.Dim("•"), t.Muted(truncate(k, 68)), t.Dim(cnt)))
			}
		} else {
			permCount := 0
			for _, d := range diags {
				if d.Code == "permission" || d.Code == "process_race" {
					permCount++
				}
			}
			if permCount == len(diags) {
				footer.WriteString(fmt.Sprintf("\n  %s %s",
					t.Warm("◐"),
					t.Dim(fmt.Sprintf("Partial view · %d OS-protected or transient items skipped (-v for details)", len(diags))),
				))
			} else {
				footer.WriteString(fmt.Sprintf("\n  %s %s",
					t.Warm("◐"),
					t.Dim(fmt.Sprintf("Partial view · %d collector notes hidden (run with -v for details)", len(diags))),
				))
			}
		}
	}
	if snap.Synthetic {
		footer.WriteString(fmt.Sprintf("\n  %s  %s  %s  %s\n",
			t.Dim("Demo"),
			t.Text("hat xray -s demo workstation"),
			t.Dim("·"),
			t.Text("hat trace -s demo workstation SYNTHETIC-0001 -d 10"),
		))
	} else {
		footer.WriteString(fmt.Sprintf("\n  %s  %s  %s  %s  %s  %s\n",
			t.Dim("Try"),
			t.Text("hat map"),
			t.Dim("·"),
			t.Text("hat xray <name>"),
			t.Dim("·"),
			t.Text("hat inspect <name|pid>"),
		))
	}
	blocks = append(blocks, footer.String())
	return blocks
}

func renderNodes(t Theme, nodes []graph.Node, total int, filterKind graph.Kind, search string) []string {
	var titleParts []string
	titleParts = append(titleParts, t.Brand("✦ Map"))
	if filterKind != "" {
		titleParts = append(titleParts, t.KindTag(filterKind))
	}
	if search != "" {
		titleParts = append(titleParts, t.Warm(fmt.Sprintf("%q", sanitize(search))))
	}
	countLabel := fmt.Sprintf("%d nodes", len(nodes))
	if total > len(nodes) {
		countLabel = fmt.Sprintf("%d of %d nodes", len(nodes), total)
	}
	titleParts = append(titleParts, t.Dim(countLabel))

	header := "\n  " + strings.Join(titleParts, "  ") + "\n  " + t.Rule(min(t.width-4, 76))
	if len(nodes) == 0 {
		return []string{header, "  " + t.Muted("No matching nodes found.") + "\n"}
	}

	var rows strings.Builder
	for _, n := range nodes {
		icon := t.KindIcon(n.Type)
		kindCol := padRight(t.KindTag(n.Type), 13)
		nameCol := padRight(t.Text(truncate(n.Name, 30)), 31)
		detail := truncateMiddle(nodeDetail(n), 24)
		detailCol := padRight(t.Muted(detail), 25)
		ref := t.Dim(shortID(n.ID))
		rows.WriteString(fmt.Sprintf("  %s %s %s %s %s\n", icon, kindCol, nameCol, detailCol, ref))
	}
	if total > len(nodes) {
		rows.WriteString("  " + t.Dim(fmt.Sprintf("Showing %d of %d · refine with 'hat map <query>' or --limit", len(nodes), total)) + "\n")
	}
	return []string{header, rows.String()}
}

func renderInspection(t Theme, g *graph.Graph, ins xray.Inspection) []string {
	n := ins.Node
	var blocks []string

	head := fmt.Sprintf("\n  %s %s  %s\n  %s",
		t.KindIcon(n.Type),
		t.Strong(sanitize(n.Name)),
		t.KindTag(n.Type),
		t.Rule(min(t.width-4, 68)),
	)
	blocks = append(blocks, head)

	var meta strings.Builder
	kv := func(k, v string) {
		if v == "" {
			return
		}
		meta.WriteString(fmt.Sprintf("  %s %s\n", padRight(t.Muted(k), 13), t.Text(sanitize(v))))
	}
	kv("id", n.ID)
	m := n.Metadata
	if m.PID > 0 {
		kv("pid", fmt.Sprintf("%d", m.PID))
	}
	if m.PPID > 0 {
		kv("parent pid", fmt.Sprintf("%d", m.PPID))
	}
	kv("state", m.State)
	kv("os", m.OS)
	kv("version", m.Version)
	kv("ecosystem", m.Ecosystem)
	kv("path", m.Path)
	kv("protocol", m.Protocol)
	kv("local", m.Local)
	kv("remote", m.Remote)
	kv("namespace", m.Namespace)
	kv("replacement", m.Replacement)
	kv("url", m.URL)
	kv("applicability", m.Applicability)
	if m.Synthetic {
		kv("dataset", "synthetic demonstration")
	}
	blocks = append(blocks, strings.TrimRight(meta.String(), "\n"))

	// Direct incoming & outgoing connections for instant context
	if g != nil {
		doc := g.Document()
		var incoming, outgoing []graph.Edge
		for _, e := range doc.Edges {
			if e.Source == n.ID {
				outgoing = append(outgoing, e)
			}
			if e.Target == n.ID {
				incoming = append(incoming, e)
			}
		}
		if len(incoming)+len(outgoing) > 0 {
			var rel strings.Builder
			rel.WriteString("\n  " + t.WarmBold("Connections"))
			shown := 0
			for _, e := range incoming {
				if shown >= 10 {
					break
				}
				if peer, ok := g.Node(e.Source); ok {
					rel.WriteString(fmt.Sprintf("\n    %s %s %s %s  %s",
						t.Dim("◂"),
						padRight(t.Muted(relationLabel(e.Type)), 13),
						t.KindIcon(peer.Type),
						t.Text(truncate(peer.Name, 32)),
						t.Dim(shortID(peer.ID)),
					))
					shown++
				}
			}
			for _, e := range outgoing {
				if shown >= 16 {
					break
				}
				if peer, ok := g.Node(e.Target); ok {
					rel.WriteString(fmt.Sprintf("\n    %s %s %s %s  %s",
						t.Warm("▸"),
						padRight(t.Muted(relationLabel(e.Type)), 13),
						t.KindIcon(peer.Type),
						t.Text(truncate(peer.Name, 32)),
						t.Dim(shortID(peer.ID)),
					))
					shown++
				}
			}
			total := len(incoming) + len(outgoing)
			if total > shown {
				rel.WriteString(fmt.Sprintf("\n    %s", t.Dim(fmt.Sprintf("+%d more  →  hat xray %s", total-shown, shortID(n.ID)))))
			}
			blocks = append(blocks, rel.String())
		}
	}

	// Evidence records
	if len(ins.Evidence) > 0 {
		var ev strings.Builder
		ev.WriteString("\n  " + t.Brand("Evidence"))
		for _, rec := range ins.Evidence {
			ev.WriteString(fmt.Sprintf("\n    %s %s  %s  %s",
				t.Good("•"),
				t.Strong(string(rec.Category)),
				t.Text(sanitize(rec.Method)),
				t.Dim("← "+truncateMiddle(rec.Source, 42)),
			))
			if rec.Detail != "" {
				ev.WriteString(fmt.Sprintf("\n      %s", t.Muted(sanitize(rec.Detail))))
			}
		}
		ev.WriteString("\n")
		blocks = append(blocks, ev.String())
	}
	return blocks
}

func renderTree(t Theme, rootID string, walk graph.Walk, reverse bool, title string, note string) []string {
	if len(walk.Nodes) == 0 {
		return []string{"\n  " + t.Muted("No connected nodes found.") + "\n"}
	}
	byID := make(map[string]graph.Node, len(walk.Nodes))
	for _, n := range walk.Nodes {
		byID[n.ID] = n
	}
	root, ok := byID[rootID]
	if !ok {
		root = walk.Nodes[0]
		rootID = root.ID
	}

	type childEdge struct {
		rel  graph.Relation
		next string
	}
	adj := map[string][]childEdge{}
	for _, e := range walk.Edges {
		from, to := e.Source, e.Target
		if reverse {
			from, to = e.Target, e.Source
		}
		if _, ok := byID[to]; ok {
			adj[from] = append(adj[from], childEdge{rel: e.Type, next: to})
		}
	}
	for k := range adj {
		sort.Slice(adj[k], func(i, j int) bool {
			ni, nj := byID[adj[k][i].next], byID[adj[k][j].next]
			if ni.Type != nj.Type {
				return ni.Type < nj.Type
			}
			return ni.Name < nj.Name
		})
	}

	header := fmt.Sprintf("\n  %s  %s %s  %s\n  %s",
		t.Brand("✦ "+title),
		t.KindIcon(root.Type),
		t.Strong(sanitize(root.Name)),
		t.Dim(fmt.Sprintf("(%d nodes, %d links)", len(walk.Nodes), len(walk.Edges))),
		t.Rule(min(t.width-4, 70)),
	)

	var sb strings.Builder
	detail := nodeDetail(root)
	if detail != "" {
		detail = "  " + t.Muted(detail)
	}
	sb.WriteString(fmt.Sprintf("  %s %s  %s%s\n", t.KindIcon(root.Type), t.Strong(sanitize(root.Name)), t.KindTag(root.Type), detail))

	expanded := map[string]bool{rootID: true}
	var visit func(id string, prefix string, depth int)
	visit = func(id string, prefix string, depth int) {
		children := adj[id]
		for i, ch := range children {
			last := i == len(children)-1
			branch := "├─ "
			nextPrefix := prefix + "│  "
			if last {
				branch = "└─ "
				nextPrefix = prefix + "   "
			}
			arrow := relationLabel(ch.rel) + " ▸"
			if reverse {
				arrow = "◂ " + relationLabel(ch.rel)
			}
			node := byID[ch.next]
			sub := nodeDetail(node)
			if sub != "" {
				sub = "  " + t.Muted(truncateMiddle(sub, 26))
			}
			if expanded[ch.next] {
				sb.WriteString(fmt.Sprintf("  %s%s%s %s %s%s %s\n",
					t.Dim(prefix),
					t.Dim(branch),
					t.Muted(arrow),
					t.KindIcon(node.Type),
					t.Text(sanitize(node.Name)),
					sub,
					t.Dim("↻"),
				))
				continue
			}
			expanded[ch.next] = true
			sb.WriteString(fmt.Sprintf("  %s%s%s %s %s%s  %s\n",
				t.Dim(prefix),
				t.Dim(branch),
				t.Muted(arrow),
				t.KindIcon(node.Type),
				t.Text(sanitize(node.Name)),
				sub,
				t.Dim(shortID(node.ID)),
			))
			if depth < 12 {
				visit(ch.next, nextPrefix, depth+1)
			}
		}
	}
	visit(rootID, "", 0)

	var foot strings.Builder
	if walk.Truncated {
		foot.WriteString("  " + t.Warm("◐") + " " + t.Dim("View bounded by --depth / --limit.") + "\n")
	}
	if note != "" {
		foot.WriteString("  " + t.Dim(note) + "\n")
	}
	return []string{header, strings.TrimRight(sb.String(), "\n"), foot.String()}
}

func renderTrace(t Theme, fromNode, toNode graph.Node, walk graph.Walk, depth int) []string {
	header := fmt.Sprintf("\n  %s  %s %s  %s  %s %s\n  %s",
		t.Brand("✦ Trace"),
		t.KindIcon(fromNode.Type),
		t.Strong(sanitize(fromNode.Name)),
		t.Dim("──▸"),
		t.KindIcon(toNode.Type),
		t.Strong(sanitize(toNode.Name)),
		t.Rule(min(t.width-4, 70)),
	)
	if len(walk.Nodes) == 0 {
		msg := fmt.Sprintf("  %s", t.Muted(fmt.Sprintf("No directed path observed within depth %d.", depth)))
		if walk.Truncated {
			msg += "\n  " + t.Dim(fmt.Sprintf("Try a deeper search: hat trace %s %s --depth %d", shortID(fromNode.ID), shortID(toNode.ID), min(32, max(10, depth*2))))
		}
		return []string{header, msg + "\n"}
	}

	var chain strings.Builder
	for i, n := range walk.Nodes {
		sub := nodeDetail(n)
		if sub != "" {
			sub = "  " + t.Muted(sub)
		}
		chain.WriteString(fmt.Sprintf("    %s %s  %s%s  %s\n",
			t.KindIcon(n.Type),
			t.Strong(sanitize(n.Name)),
			t.KindTag(n.Type),
			sub,
			t.Dim(shortID(n.ID)),
		))
		if i < len(walk.Edges) {
			e := walk.Edges[i]
			proofCnt := len(e.Evidence)
			pLabel := "1 proof"
			if proofCnt != 1 {
				pLabel = fmt.Sprintf("%d proofs", proofCnt)
			}
			chain.WriteString(fmt.Sprintf("    %s  %s  %s\n    %s\n",
				t.Dim("│"),
				t.Warm(relationLabel(e.Type)),
				t.Dim("("+pLabel+")"),
				t.Dim("▼"),
			))
		}
	}
	return []string{header, chain.String()}
}

func renderExplanation(t Theme, fromNode, toNode graph.Node, exp xray.Explanation) []string {
	header := fmt.Sprintf("\n  %s  %s %s  %s  %s %s\n  %s",
		t.Brand("✦ Explain"),
		t.KindIcon(fromNode.Type),
		t.Strong(sanitize(fromNode.Name)),
		t.Dim("──▸"),
		t.KindIcon(toNode.Type),
		t.Strong(sanitize(toNode.Name)),
		t.Rule(min(t.width-4, 70)),
	)

	var body strings.Builder
	for _, e := range exp.Edges {
		extra := ""
		if e.Metadata.Indirect {
			extra = " (indirect)"
		}
		if e.Metadata.Replacement != "" {
			extra += " → " + sanitize(e.Metadata.Replacement)
		}
		body.WriteString(fmt.Sprintf("  %s %s%s\n", t.Warm("▸"), t.Strong(relationLabel(e.Type)), t.Muted(extra)))
	}
	body.WriteString("\n  " + t.Brand("Evidence"))
	for _, rec := range exp.Evidence {
		body.WriteString(fmt.Sprintf("\n    %s %s  %s\n      %s %s\n      %s %s",
			t.Good("•"),
			t.Strong(string(rec.Category)),
			t.Text(sanitize(rec.Method)),
			t.Muted("source  "),
			t.Text(sanitize(rec.Source)),
			t.Muted("observed"),
			t.Dim(rec.ObservedAt.Local().Format("2006-01-02 15:04:05")),
		))
		if rec.Detail != "" {
			body.WriteString(fmt.Sprintf("\n      %s %s", t.Muted("note    "), t.Muted(sanitize(rec.Detail))))
		}
	}
	body.WriteString("\n")
	return []string{header, body.String()}
}

func renderEvidence(t Theme, rec evidence.Evidence) []string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n  %s  %s\n  %s\n", t.Brand("✦ Evidence"), t.Strong(string(rec.Category)), t.Rule(min(t.width-4, 64))))
	row := func(k, v string) {
		if v != "" {
			sb.WriteString(fmt.Sprintf("  %s %s\n", padRight(t.Muted(k), 12), t.Text(sanitize(v))))
		}
	}
	row("id", rec.ID)
	row("category", string(rec.Category))
	row("method", rec.Method)
	row("source", rec.Source)
	row("observed", rec.ObservedAt.Local().Format("2006-01-02 15:04:05"))
	row("detail", rec.Detail)
	return []string{sb.String()}
}

func renderSnapshots(t Theme, rows []storage.DesktopSummary) []string {
	now := time.Now()
	header := fmt.Sprintf("\n  %s  %s\n  %s",
		t.Brand("✦ Snapshots"),
		t.Dim(fmt.Sprintf("%d listed", len(rows))),
		t.Rule(min(t.width-4, 70)),
	)
	if len(rows) == 0 {
		return []string{
			header,
			fmt.Sprintf("  %s\n  %s\n", t.Muted("No snapshots saved yet."), t.Dim("Run 'hat' to capture your first snapshot, or 'hat demo' for an example.")),
		}
	}

	var sb strings.Builder
	for i, r := range rows {
		marker := " "
		latestTag := ""
		if i == 0 {
			marker = t.Good("●")
			latestTag = "  " + t.Warm("latest")
		}
		ts, _ := time.Parse(time.RFC3339Nano, r.StartedAt)
		when := sanitize(r.StartedAt)
		age := ""
		if !ts.IsZero() {
			when = ts.Local().Format("2006-01-02 15:04:05")
			age = formatAge(ts, now)
		}
		badge := t.Good("complete")
		if r.Synthetic {
			badge = t.Warm("demo")
		} else if !r.Complete {
			badge = t.Muted("partial")
		}
		sb.WriteString(fmt.Sprintf("  %s %s  %s  %s  %s%s\n",
			marker,
			padRight(t.Strong(shortID(r.ID)), 19),
			padRight(t.Text(when), 20),
			padRight(t.Dim(age), 11),
			badge,
			latestTag,
		))
	}
	return []string{header, sb.String()}
}

func renderDiff(t Theme, a, b snapshot.Snapshot, d snapshot.Diff) []string {
	now := time.Now()
	nodesA := map[string]graph.Node{}
	nodesB := map[string]graph.Node{}
	for _, n := range a.Graph.Nodes {
		nodesA[n.ID] = n
	}
	for _, n := range b.Graph.Nodes {
		nodesB[n.ID] = n
	}

	header := fmt.Sprintf("\n  %s  %s %s  %s  %s %s\n  %s",
		t.Brand("✦ Diff"),
		t.Strong(shortID(a.ID)),
		t.Dim("("+formatAge(a.StartedAt, now)+")"),
		t.Dim("──▸"),
		t.Strong(shortID(b.ID)),
		t.Dim("("+formatAge(b.StartedAt, now)+")"),
		t.Rule(min(t.width-4, 72)),
	)

	summary := fmt.Sprintf("  %s   %s   %s   %s\n  %s   %s   %s   %s",
		padRight(t.Muted("Nodes"), 8),
		t.Good(fmt.Sprintf("+%d added", len(d.Nodes.Added))),
		t.Warm(fmt.Sprintf("~%d changed", len(d.Nodes.Changed))),
		t.DangerSoft(fmt.Sprintf("-%d unobserved", len(d.Nodes.Removed))),
		padRight(t.Muted("Links"), 8),
		t.Good(fmt.Sprintf("+%d added", len(d.Edges.Added))),
		t.Warm(fmt.Sprintf("~%d changed", len(d.Edges.Changed))),
		t.DangerSoft(fmt.Sprintf("-%d unobserved", len(d.Edges.Removed))),
	)

	blocks := []string{header, summary}
	if len(d.Nodes.Added) == 0 && len(d.Nodes.Changed) == 0 && len(d.Nodes.Removed) == 0 &&
		len(d.Edges.Added) == 0 && len(d.Edges.Changed) == 0 && len(d.Edges.Removed) == 0 {
		blocks = append(blocks, "\n  "+t.Good("✓")+" "+t.Text("Snapshots have identical graph nodes and links.")+"\n")
		return blocks
	}

	renderGroup := func(label string, sign string, paint func(string) string, ids []string, lookup map[string]graph.Node) {
		if len(ids) == 0 {
			return
		}
		var sb strings.Builder
		sb.WriteString("\n  " + paint(label))
		limit := min(10, len(ids))
		for i := 0; i < limit; i++ {
			id := ids[i]
			if n, ok := lookup[id]; ok {
				sub := nodeDetail(n)
				if sub != "" {
					sub = " · " + sub
				}
				sb.WriteString(fmt.Sprintf("\n    %s %s %s %s%s",
					paint(sign),
					t.KindIcon(n.Type),
					padRight(t.Text(truncate(n.Name, 28)), 28),
					t.KindTag(n.Type),
					t.Muted(truncateMiddle(sub, 26)),
				))
			} else {
				sb.WriteString(fmt.Sprintf("\n    %s %s", paint(sign), t.Muted(shortID(id))))
			}
		}
		if len(ids) > limit {
			sb.WriteString(fmt.Sprintf("\n    %s", t.Dim(fmt.Sprintf("+%d more", len(ids)-limit))))
		}
		blocks = append(blocks, sb.String())
	}

	renderGroup("Added", "+", t.Good, d.Nodes.Added, nodesB)
	renderGroup("Changed", "~", t.Warm, d.Nodes.Changed, nodesB)
	renderGroup("Unobserved in newer snapshot", "-", t.DangerSoft, d.Nodes.Removed, nodesA)

	blocks = append(blocks, "\n  "+t.Dim(sanitize(d.Note))+"\n")
	return blocks
}

func renderVulnerabilities(t Theme, g *graph.Graph, vulns []graph.Node) []string {
	header := fmt.Sprintf("\n  %s  %s\n  %s",
		t.Brand("✦ Advisories"),
		t.Dim("exploitability & code reachability unknown"),
		t.Rule(min(t.width-4, 70)),
	)
	if len(vulns) == 0 {
		return []string{
			header,
			fmt.Sprintf("  %s %s\n  %s\n",
				t.Good("✓"),
				t.Text("No known advisories recorded in this snapshot."),
				t.Dim("Opt-in OSV check: hat vulns refresh --online --public-module <module-path>"),
			),
		}
	}

	affected := map[string][]graph.Node{}
	if g != nil {
		for _, e := range g.Document().Edges {
			if e.Type == graph.AffectedBy {
				if m, ok := g.Node(e.Source); ok {
					affected[e.Target] = append(affected[e.Target], m)
				}
			}
		}
	}

	var sb strings.Builder
	for _, v := range vulns {
		sb.WriteString(fmt.Sprintf("  %s %s", t.Danger("▲"), t.Strong(sanitize(v.Name))))
		if v.Metadata.URL != "" {
			sb.WriteString("  " + t.Info(sanitize(v.Metadata.URL)))
		}
		sb.WriteString("\n")
		for _, m := range affected[v.ID] {
			ver := ""
			if m.Metadata.Version != "" {
				ver = " " + sanitize(m.Metadata.Version)
			}
			sb.WriteString(fmt.Sprintf("    %s %s %s%s\n", t.Dim("◂"), t.KindIcon(graph.Module), t.Text(sanitize(m.Name)), t.Warm(ver)))
		}
	}
	return []string{header, sb.String()}
}

func renderRefreshResult(t Theme, snap snapshot.Snapshot, r security.Result) []string {
	found := 0
	for _, m := range r.Matches {
		found += len(m.Vulnerabilities)
	}
	header := fmt.Sprintf("\n  %s  %s\n  %s",
		t.Brand("✦ OSV Advisory Check"),
		t.Muted(shortID(snap.ID)),
		t.Rule(min(t.width-4, 68)),
	)
	status := t.Good(fmt.Sprintf("✓ %d advisories matched", found))
	if found > 0 {
		status = t.Danger(fmt.Sprintf("▲ %d advisory matches recorded", found))
	}
	body := fmt.Sprintf("  %s\n  %s %d modules checked   %s %d skipped (not allowlisted or unversioned)\n",
		status,
		t.Strong("•"),
		len(r.Matches),
		t.Dim("•"),
		len(r.Skipped),
	)
	return []string{header, body}
}

func renderDoctor(t Theme, osName, goVer string, sysSupported bool, dbPath string) []string {
	sysIcon := t.Good("✓")
	sysNote := "ready (procfs + Go buildinfo)"
	if !sysSupported {
		sysIcon = t.Danger("✕")
		sysNote = "requires Linux"
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n  %s  %s\n  %s\n", t.Brand("✦ hattical doctor"), t.Dim("v"+Version), t.Rule(min(t.width-4, 64))))
	sb.WriteString(fmt.Sprintf("  %s %s %s\n", sysIcon, padRight(t.Muted("System collector"), 18), t.Text(sysNote)))
	sb.WriteString(fmt.Sprintf("  %s %s %s (%s)\n", t.Good("✓"), padRight(t.Muted("Runtime"), 18), t.Text(goVer), t.Muted(osName)))
	sb.WriteString(fmt.Sprintf("  %s %s %s\n", t.Good("✓"), padRight(t.Muted("Network policy"), 18), t.Text("offline by default")))
	sb.WriteString(fmt.Sprintf("  %s %s %s\n", t.Good("✓"), padRight(t.Muted("Local storage"), 18), t.Dim(sanitize(dbPath))))
	return []string{sb.String()}
}

func renderHelp(t Theme) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n  %s  %s\n", t.Brand("✦ hattical"), t.Muted("See beyond the surface.")))
	sb.WriteString("  " + t.Rule(66) + "\n\n")

	section := func(title string, rows [][2]string) {
		sb.WriteString("  " + t.WarmBold(title) + "\n")
		for _, r := range rows {
			sb.WriteString(fmt.Sprintf("    %s %s\n", padRight(t.Strong(r[0]), 27), t.Muted(r[1])))
		}
		sb.WriteString("\n")
	}

	section("Quick Start", [][2]string{
		{"hat", "Scan right now and show a clean visual summary"},
		{"hat demo", "Load & explore the built-in offline example"},
		{"hat status", "Show the latest snapshot dashboard without rescanning"},
	})
	section("Explore (accepts names, PIDs, or #short-ids)", [][2]string{
		{"hat map [query]", "List or filter processes, modules, sockets, binaries"},
		{"hat inspect <target>", "Show full details, links & provenance for one item"},
		{"hat xray <target>", "Draw a tree of outgoing connections & dependencies"},
		{"hat impact <target>", "See what upstream binaries/projects depend on an item"},
		{"hat trace <from> <to>", "Find the shortest evidence-backed path between two items"},
		{"hat explain <from> <to>", "Show why two items are directly linked"},
	})
	section("Snapshots & Advisories", [][2]string{
		{"hat scan [path]", "Scan system, a Go project folder, or both"},
		{"hat diff [A] [B]", "Compare two snapshots (defaults to previous → latest)"},
		{"hat history", "List saved local snapshots"},
		{"hat vulns", "List or refresh opt-in OSV advisory matches"},
		{"hat export / import", "Export snapshot JSON to stdout or import a file"},
		{"hat doctor", "Check local environment & capabilities"},
	})

	sb.WriteString(fmt.Sprintf("  %s  %s · %s · %s · %s\n",
		t.Dim("Flags"),
		t.Muted("--json (machine output)"),
		t.Muted("--type <kind>"),
		t.Muted("--depth <n>"),
		t.Muted("-v (verbose notes)"),
	))
	sb.WriteString(fmt.Sprintf("  %s   %s\n\n", t.Dim("More"), t.Muted("hat <command> --help")))
	return sb.String()
}

func renderError(t Theme, err error) string {
	var amb *AmbiguousNodeError
	if errors.As(err, &amb) {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("\n  %s %s\n", t.Warm("◐"), t.Strong(fmt.Sprintf("Multiple matches for %q — pick a specific target:", sanitize(amb.Query)))))
		limit := min(8, len(amb.Candidates))
		for i := 0; i < limit; i++ {
			c := amb.Candidates[i]
			detail := nodeDetail(c)
			if detail != "" {
				detail = "  " + t.Muted(detail)
			}
			sb.WriteString(fmt.Sprintf("    %s %s  %s%s  %s\n",
				padRight(t.Warm(shortID(c.ID)), 16),
				t.KindIcon(c.Type),
				t.Text(truncate(c.Name, 32)),
				detail,
				t.Dim(string(c.Type)),
			))
		}
		if len(amb.Candidates) > limit {
			sb.WriteString(fmt.Sprintf("    %s\n", t.Dim(fmt.Sprintf("+%d more · narrow with 'hat map %s'", len(amb.Candidates)-limit, sanitize(amb.Query)))))
		}
		return sb.String()
	}

	var svcErr *service.Error
	if errors.Is(err, sql.ErrNoRows) || (errors.As(err, &svcErr) && svcErr.Code == "not_found" && strings.Contains(svcErr.Message, "no rows")) {
		return fmt.Sprintf("\n  %s %s\n    %s\n",
			t.Warm("✦"),
			t.Strong("No snapshots stored yet."),
			t.Muted("Run 'hat' to scan right now, or 'hat demo' to explore an offline example."),
		)
	}

	return fmt.Sprintf("  %s %s", t.Danger("✕"), t.Text(sanitize(err.Error())))
}
