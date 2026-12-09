package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DELMEERs/hattical/internal/demo"
)

func TestCLIWorkflow(t *testing.T) {
	dir := t.TempDir()
	v, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "demo.json")
	if e = os.WriteFile(file, b, 0600); e != nil {
		t.Fatal(e)
	}
	db := filepath.Join(dir, "db")
	for _, args := range [][]string{
		{"version"},
		{"doctor"},
		{"import", file},
		{"status"},
		{"map"},
		{"inspect", "demo:binary"},
		{"xray", "demo:host"},
		{"trace", "demo:host", "demo:vulnerability", "--depth", "10"},
		{"impact", "demo:module"},
		{"explain", "demo:process", "demo:binary"},
		{"snapshot", "list"},
		{"snapshot", "show", v.ID},
		{"diff", v.ID, v.ID},
		{"vulnerabilities", "list"},
		{"export"},
		{"snapshot", "delete", v.ID},
	} {
		var out, diag bytes.Buffer
		args = append(args, "--db", db, "--json")
		if code := Execute(context.Background(), args, &out, &diag); code != 0 {
			t.Fatalf("%v: %d %s", args, code, diag.String())
		}
		if !json.Valid(out.Bytes()) {
			t.Fatalf("not JSON: %s", out.String())
		}
		if diag.Len() != 0 {
			t.Fatal(diag.String())
		}
	}
	var out, diag bytes.Buffer
	if code := Execute(context.Background(), []string{"import", file + ".missing", "--db", db, "--json"}, &out, &diag); code == 0 || out.Len() != 0 || !json.Valid(diag.Bytes()) {
		t.Fatal(code, out.String(), diag.String())
	}
}

func TestHelpAndOfflineGuard(t *testing.T) {
	var out, diag bytes.Buffer
	if code := Execute(context.Background(), []string{"--help"}, &out, &diag); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "Quick Start") {
		t.Fatalf("expected minimalist help output, got: %s", out.String())
	}
	out.Reset()
	diag.Reset()
	if code := Execute(context.Background(), []string{"vulnerabilities", "refresh", "--db", filepath.Join(t.TempDir(), "db"), "--json"}, &out, &diag); code != 2 {
		t.Fatal(code, diag.String())
	}
}

func TestHumanWorkflowAndSmartResolution(t *testing.T) {
	db := filepath.Join(t.TempDir(), "human.db")
	run := func(args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		full := append(args, "--db", db)
		if code := Execute(context.Background(), full, &out, &diag); code != 0 {
			t.Fatalf("%v failed with code %d: %s", args, code, diag.String())
		}
		if strings.Contains(out.String(), "\x1b[") {
			t.Fatalf("non-TTY buffer output should not contain ANSI escapes: %q", out.String())
		}
		return out.String()
	}

	// 1. Built-in demo command
	demoOut := run("demo")
	if !strings.Contains(demoOut, "SYNTHETIC-0001") || !strings.Contains(demoOut, "synthetic workstation") {
		t.Fatalf("unexpected demo dashboard: %s", demoOut)
	}

	// 2. Smart human resolution by substring, basename, and friendly aliases
	xrayOut := run("xray", "workstation", "--depth", "6")
	if !strings.Contains(xrayOut, "├─") || !strings.Contains(xrayOut, "synthetic Go worker") {
		t.Fatalf("expected tree output for xray, got: %s", xrayOut)
	}

	traceOut := run("trace", "workstation", "SYNTHETIC-0001", "--depth", "10")
	if !strings.Contains(traceOut, "affected by") || !strings.Contains(traceOut, "▼") {
		t.Fatalf("expected visual trace chain, got: %s", traceOut)
	}

	impactOut := run("impact", "dep", "--depth", "10")
	if !strings.Contains(impactOut, "Impact") || !strings.Contains(impactOut, "synthetic project") {
		t.Fatalf("expected upstream impact tree, got: %s", impactOut)
	}

	inspectOut := run("inspect", "Go worker")
	if !strings.Contains(inspectOut, "Connections") || !strings.Contains(inspectOut, "Evidence") {
		t.Fatalf("expected rich inspection output, got: %s", inspectOut)
	}

	explainOut := run("why", "synthetic worker", "Go worker")
	if !strings.Contains(explainOut, "executes") {
		t.Fatalf("expected explanation output, got: %s", explainOut)
	}

	mapOut := run("ls", "modules")
	if !strings.Contains(mapOut, "example.org/synthetic/lib") {
		t.Fatalf("expected filtered module map, got: %s", mapOut)
	}

	vulnsOut := run("vulns")
	if !strings.Contains(vulnsOut, "SYNTHETIC-0001") {
		t.Fatalf("expected advisory list, got: %s", vulnsOut)
	}

	// 3. Scan project via shorthand `hat scan .` and zero-arg `hat diff`
	scanOut := run("scan", "../..")
	if !strings.Contains(scanOut, "github.com/DELMEERs/hattical") {
		t.Fatalf("expected scanned project dashboard, got: %s", scanOut)
	}

	histOut := run("history")
	if !strings.Contains(histOut, "latest") || !strings.Contains(histOut, "synthetic-demo-v1") {
		t.Fatalf("expected snapshot history, got: %s", histOut)
	}

	diffOut := run("diff")
	if !strings.Contains(diffOut, "Diff") || !strings.Contains(diffOut, "Added") {
		t.Fatalf("expected automatic prev->latest diff, got: %s", diffOut)
	}

	statusOut := run("status", "--snapshot", "prev")
	if !strings.Contains(statusOut, "synthetic workstation") {
		t.Fatalf("expected previous snapshot status, got: %s", statusOut)
	}

	// 4. Ambiguous node query returns exit code 2 with disambiguation candidates
	var out, diag bytes.Buffer
	code := Execute(context.Background(), []string{"inspect", "leaanthony", "--db", db}, &out, &diag)
	if code != 2 || !strings.Contains(diag.String(), "Multiple matches") {
		t.Fatalf("expected ambiguity error (code 2), got code=%d diag=%q", code, diag.String())
	}
}

func TestThemeSanitizeAndAlignment(t *testing.T) {
	dirty := "evil\x1b]52;c;aGVsbG8=\x07name\nline2"
	clean := sanitize(dirty)
	if strings.Contains(clean, "\x1b") || strings.Contains(clean, "\x07") || strings.Contains(clean, "\n") {
		t.Fatalf("control chars not stripped: %q", clean)
	}

	tr := Theme{level: colorTrue, width: 92, tty: true}
	colored := tr.Warm("hello")
	if visWidth(colored) != 5 {
		t.Fatalf("expected visible width 5, got %d", visWidth(colored))
	}
	padded := padRight(colored, 12)
	if visWidth(padded) != 12 {
		t.Fatalf("expected padded visible width 12, got %d", visWidth(padded))
	}
}
