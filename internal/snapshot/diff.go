package snapshot

import (
	"github.com/DELMEERs/hattical/internal/evidence"
	"sort"
)

func sortStrings(s []string) { sort.Strings(s) }
func evidenceChanges(a, b Snapshot) Changes {
	return changes(a.Graph.Evidence, b.Graph.Evidence, func(e evidence.Evidence) string { return e.ID }, func(e evidence.Evidence) evidence.Evidence { return e })
}
