// Command loadunis loads data/universities.json (an open dataset with recorded source and licence) into the
// universities table. Safe to re-run: rows are matched by external id. Usage: DATABASE_URL=... go run ./cmd/loadunis [file]
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

func main() {
	file := "data/universities.json"
	if len(os.Args) > 1 {
		file = os.Args[1]
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(2)
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		os.Exit(1)
	}
	defer pool.Close()
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
	f, err := os.Open(file)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	ins, upd, skip, err := catalog.LoadUniversities(ctx, pool, f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "load:", err)
		os.Exit(1)
	}
	fmt.Printf("inserted %d, updated %d, skipped %d\n", ins, upd, skip)
}
