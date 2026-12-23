// Package migrations embeds the SQL migration files into the API binary.
package migrations

import "embed"

// FS contains every NNNN_name.up.sql file in this directory.
//
//go:embed *.up.sql
var FS embed.FS
