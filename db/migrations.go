package db

import "embed"

// MigrationsFS contains the SQL migrations used by the database package.
//
//go:embed migrations/*.sql
var MigrationsFS embed.FS
