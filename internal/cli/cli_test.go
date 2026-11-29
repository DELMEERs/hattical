package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/DELMEERs/hattical/internal/demo"
	"os"
	"path/filepath"
	"testing"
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
	for _, args := range [][]string{{"version"}, {"doctor"}, {"import", file}, {"map"}, {"inspect", "demo:binary"}, {"xray", "demo:host"}, {"trace", "demo:host", "demo:vulnerability", "--depth", "10"}, {"impact", "demo:module"}, {"explain", "demo:process", "demo:binary"}, {"snapshot", "list"}, {"snapshot", "show", v.ID}, {"diff", v.ID, v.ID}, {"vulnerabilities", "list"}, {"export"}, {"snapshot", "delete", v.ID}} {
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
	out.Reset()
	diag.Reset()
	if code := Execute(context.Background(), []string{"vulnerabilities", "refresh", "--db", filepath.Join(t.TempDir(), "db"), "--json"}, &out, &diag); code != 2 {
		t.Fatal(code, diag.String())
	}
}
