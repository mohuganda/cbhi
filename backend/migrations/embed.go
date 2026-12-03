// Package migrations embeds the SQL schema migrations so that the API binary
// can apply them without the migration files or a separate tool.
package migrations

import "embed"

// Files holds every <version>_<name>.up.sql and .down.sql migration.
//
//go:embed *.sql
var Files embed.FS
