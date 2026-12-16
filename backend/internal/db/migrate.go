package db

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AutoMigrate applies pending *.sql migration files from migrationsDir in lexicographical order.
func AutoMigrate(ctx context.Context, conn *sql.DB, migrationsDir string) error {
	if conn == nil {
		return fmt.Errorf("connexió de base de dades nil")
	}

	const createTableSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version TEXT PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);`
	if _, err := conn.ExecContext(ctx, createTableSQL); err != nil {
		return fmt.Errorf("error creant taula schema_migrations: %w", err)
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("error llegint directori de migracions %s: %w", migrationsDir, err)
	}

	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)

	for _, name := range files {
		var alreadyApplied bool
		err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name).Scan(&alreadyApplied)
		if err != nil {
			return fmt.Errorf("error comprovant migració %s: %w", name, err)
		}
		if alreadyApplied {
			continue
		}

		content, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			return fmt.Errorf("error llegint migració %s: %w", name, err)
		}

		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("error iniciant transacció per %s: %w", name, err)
		}

		if _, err := tx.ExecContext(ctx, string(content)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("error executant migració %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("error registrant migració %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("error confirmant migració %s: %w", name, err)
		}
		log.Printf("Migració SQL aplicada: %s", name)
	}

	return nil
}
