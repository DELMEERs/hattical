package snapshot_test

import (
	"encoding/json"
	"github.com/DELMEERs/hattical/internal/demo"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"strings"
	"testing"
)

func TestRoundTripDiffAndBadImport(t *testing.T) {
	a, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	v, err := snapshot.Decode(strings.NewReader(string(b)))
	if err != nil || v.ID != a.ID {
		t.Fatal(v, err)
	}
	for _, bad := range []string{"{}", string(b) + " {}", strings.Replace(string(b), `"schema_version":1`, `"schema_version":99`, 1), strings.Replace(string(b), `"complete":true`, `"complete":false`, 1), strings.Replace(string(b), `"synthetic":true`, `"unknown":true`, 1)} {
		if _, e := snapshot.Decode(strings.NewReader(bad)); e == nil {
			t.Fatalf("accepted %s", bad[:min(100, len(bad))])
		}
	}
	v.Graph.Nodes[0].Name = "changed"
	d := snapshot.Compare(a, v)
	if len(d.Nodes.Changed) != 1 || d.RemovalConfirmed {
		t.Fatal(d)
	}
	v.Graph.Nodes = v.Graph.Nodes[1:]
	d = snapshot.Compare(a, v)
	if len(d.Nodes.Removed) != 1 {
		t.Fatal(d)
	}
}
