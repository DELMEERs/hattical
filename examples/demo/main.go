// Generate a reproducible synthetic snapshot on stdout.
package main

import (
	"encoding/json"
	"fmt"
	"github.com/DELMEERs/hattical/internal/demo"
	"os"
)

func main() {
	s, err := demo.Snapshot()
	if err == nil {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(s)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
