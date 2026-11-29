// Package migrations embeds versioned SQLite migrations.
package migrations

import _ "embed"

//go:embed 001_initial.sql
var Initial string
