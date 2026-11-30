package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"uptime-up/backend/internal/config"
)

const migrationsTable = "schema_migrations"

type migration struct {
	Version  string
	UpPath   string
	DownPath string
}

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "down") {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/migrate <up|down>")
		os.Exit(2)
	}
	databaseURL, err := config.DatabaseURLFromEnv()
	if err != nil {
		fatal(err)
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		fatal(fmt.Errorf("open database: %w", err))
	}
	sqlDB, err := db.DB()
	if err != nil {
		fatal(err)
	}
	defer sqlDB.Close()

	migrations, err := loadMigrations("migrations")
	if err != nil {
		fatal(err)
	}
	if err := ensureMigrationsTable(db); err != nil {
		fatal(err)
	}
	if os.Args[1] == "up" {
		err = applyUp(db, migrations)
	} else {
		err = applyDown(db, migrations)
	}
	if err != nil {
		fatal(err)
	}
}

func loadMigrations(directory string) ([]migration, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}
	byVersion := map[string]*migration{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		var suffix string
		switch {
		case strings.HasSuffix(name, ".up.sql"):
			suffix = ".up.sql"
		case strings.HasSuffix(name, ".down.sql"):
			suffix = ".down.sql"
		default:
			continue
		}
		version := strings.TrimSuffix(name, suffix)
		if version == "" {
			return nil, fmt.Errorf("invalid migration name %q", name)
		}
		item := byVersion[version]
		if item == nil {
			item = &migration{Version: version}
			byVersion[version] = item
		}
		path := filepath.Join(directory, name)
		if suffix == ".up.sql" {
			item.UpPath = path
		} else {
			item.DownPath = path
		}
	}
	result := make([]migration, 0, len(byVersion))
	for _, item := range byVersion {
		if item.UpPath == "" || item.DownPath == "" {
			return nil, fmt.Errorf("migration %q must have both up and down files", item.Version)
		}
		result = append(result, *item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Version < result[j].Version })
	return result, nil
}

func ensureMigrationsTable(db *gorm.DB) error {
	return db.Exec("CREATE TABLE IF NOT EXISTS " + migrationsTable + " (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())").Error
}

func applyUp(db *gorm.DB, migrations []migration) error {
	for _, migration := range migrations {
		var count int64
		if err := db.Table(migrationsTable).Where("version = ?", migration.Version).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			continue
		}
		if err := executeMigration(db, migration.UpPath, migration.Version, true); err != nil {
			return err
		}
		fmt.Printf("applied %s\n", migration.Version)
	}
	return nil
}

func applyDown(db *gorm.DB, migrations []migration) error {
	var applied []string
	if err := db.Table(migrationsTable).Order("version DESC").Limit(1).Pluck("version", &applied).Error; err != nil {
		return err
	}
	if len(applied) == 0 {
		return nil
	}
	for _, migration := range migrations {
		if migration.Version == applied[0] {
			if err := executeMigration(db, migration.DownPath, migration.Version, false); err != nil {
				return err
			}
			fmt.Printf("reverted %s\n", migration.Version)
			return nil
		}
	}
	return fmt.Errorf("applied migration %q is not present on disk", applied[0])
}

func executeMigration(db *gorm.DB, path, version string, up bool) error {
	contents, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read migration %s: %w", path, err)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.WithContext(context.Background()).Exec(string(contents)).Error; err != nil {
			return fmt.Errorf("execute migration %s: %w", version, err)
		}
		if up {
			return tx.Table(migrationsTable).Create(map[string]any{"version": version}).Error
		}
		return tx.Exec("DELETE FROM "+migrationsTable+" WHERE version = ?", version).Error
	})
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
