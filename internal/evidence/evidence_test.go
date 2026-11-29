package evidence

import (
	"testing"
	"time"
)

func TestEvidence(t *testing.T) {
	e := New("fixture", "read", Observed, time.Now(), "")
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Category = "guess"
	if e.Validate() == nil {
		t.Fatal("category")
	}
	if (Evidence{}).Validate() == nil {
		t.Fatal("empty")
	}
	if ID("x", "ab", "c") == ID("x", "a", "bc") {
		t.Fatal("ambiguous identity")
	}
	if ID("process", "boot", "1", "100") == ID("process", "boot", "1", "101") {
		t.Fatal("reused PID identity")
	}
}
