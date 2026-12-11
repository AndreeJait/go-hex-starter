// Package db embeds the SQL migrations, so binaries carry them and
// cmd/migrate needs no files on disk.
package db

import "embed"

// Migrations holds migrations/*.sql (goose format). The same files are the
// schema sqlc reads (sqlc.yaml).
//
//go:embed migrations/*.sql
var Migrations embed.FS
