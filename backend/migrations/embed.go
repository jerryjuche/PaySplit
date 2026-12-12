// Package migrations holds the SQL files. They are embedded in the binary so
// a Render deploy applies them at start.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
