// Package migrations embebe los scripts SQL versionados del esquema AC-SST.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
