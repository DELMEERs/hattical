// Package evidence records provenance without assigning arbitrary confidence scores.
package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

type Category string

const (
	Observed Category = "observed"
	Declared Category = "declared"
	Inferred Category = "inferred"
)

type Evidence struct {
	ID               string    `json:"id"`
	Source           string    `json:"source"`
	Method           string    `json:"method"`
	ObservedAt       time.Time `json:"observed_at"`
	Category         Category  `json:"category"`
	CollectorVersion string    `json:"collector_version"`
	Detail           string    `json:"detail,omitempty"`
}

// ID hashes length-delimited JSON, avoiding ambiguous concatenation.
func ID(kind string, parts ...string) string {
	b, _ := json.Marshal(parts)
	h := sha256.Sum256(b)
	return kind + ":" + hex.EncodeToString(h[:16])
}
func New(source, method string, category Category, at time.Time, detail string) Evidence {
	e := Evidence{Source: source, Method: method, ObservedAt: at.UTC(), Category: category, CollectorVersion: "1", Detail: detail}
	e.ID = ID("evidence", source, method, string(category), e.ObservedAt.Format(time.RFC3339Nano), detail)
	return e
}
func (e Evidence) Validate() error {
	if e.ID == "" || e.Source == "" || e.Method == "" || e.ObservedAt.IsZero() || e.CollectorVersion == "" {
		return fmt.Errorf("incomplete evidence")
	}
	if e.Category != Observed && e.Category != Declared && e.Category != Inferred {
		return fmt.Errorf("invalid evidence category %q", e.Category)
	}
	return nil
}
