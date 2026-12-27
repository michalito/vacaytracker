// Package migrations holds the database schema. The files are part of the program, so it can
// be started from any directory.
package migrations

import "embed"

// Files are the migrations, in the order of their names
//
//go:embed *.sql
var Files embed.FS
