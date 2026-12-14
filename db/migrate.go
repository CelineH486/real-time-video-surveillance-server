package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type migration struct {
	version string
	name    string
	content string
}

// Migrate applies pending SQL migrations in numeric order and records each
// successful version. Existing databases without a history table are upgraded
// by re-running the idempotent baseline migrations before applying new ones.
func Migrate(ctx context.Context, dbConn *sql.DB) error {
	migrations, err := loadMigrations()
	if err != nil {
		return err
	}

	if _, err := dbConn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("create migration history: %w", err)
	}

	applied, err := appliedMigrations(ctx, dbConn)
	if err != nil {
		return err
	}
	if err := validateMigrationHistory(migrations, applied); err != nil {
		return err
	}

	for _, item := range migrations {
		if applied[item.version] {
			continue
		}

		tx, err := dbConn.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s (%s): %w", item.version, item.name, err)
		}

		if _, err := tx.ExecContext(ctx, item.content); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s (%s): %w", item.version, item.name, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO schema_migrations (version) VALUES ($1)
			ON CONFLICT (version) DO NOTHING
		`, item.version); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s (%s): %w", item.version, item.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s (%s): %w", item.version, item.name, err)
		}
		applied[item.version] = true
	}

	return nil
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}

	migrations := make([]migration, 0, len(entries))
	seenVersions := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		separator := strings.IndexByte(entry.Name(), '_')
		if separator != 3 {
			return nil, fmt.Errorf("invalid migration filename %q: expected a three-digit version prefix", entry.Name())
		}
		version := entry.Name()[:separator]
		if _, err := strconv.Atoi(version); err != nil {
			return nil, fmt.Errorf("invalid migration version in %q: %w", entry.Name(), err)
		}
		if seenVersions[version] {
			return nil, fmt.Errorf("duplicate migration version %s", version)
		}
		seenVersions[version] = true

		content, err := fs.ReadFile(migrationFiles, "migrations/"+entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		migrations = append(migrations, migration{
			version: version,
			name:    entry.Name(),
			content: string(content),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})
	if len(migrations) == 0 {
		return nil, fmt.Errorf("no SQL migrations found")
	}
	for i, item := range migrations {
		want := fmt.Sprintf("%03d", i)
		if item.version != want {
			return nil, fmt.Errorf("missing migration version %s before %s", want, item.version)
		}
	}

	return migrations, nil
}

func appliedMigrations(ctx context.Context, dbConn *sql.DB) (map[string]bool, error) {
	rows, err := dbConn.QueryContext(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, fmt.Errorf("read migration history: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("read migration history version: %w", err)
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read migration history: %w", err)
	}
	return applied, nil
}

func validateMigrationHistory(migrations []migration, applied map[string]bool) error {
	versionIndex := make(map[string]int, len(migrations))
	for i, item := range migrations {
		versionIndex[item.version] = i
	}

	lastApplied := -1
	for version := range applied {
		index, exists := versionIndex[version]
		if !exists {
			return fmt.Errorf("database records unknown migration version %s", version)
		}
		if index > lastApplied {
			lastApplied = index
		}
	}

	for i := 0; i <= lastApplied; i++ {
		if !applied[migrations[i].version] {
			return fmt.Errorf("migration history is missing version %s before a later applied version", migrations[i].version)
		}
	}
	return nil
}
