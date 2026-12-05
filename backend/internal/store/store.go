package store

import (
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
)

func Migrate(db *sql.DB, migrations fs.FS) error {
	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var legacySchema int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='customers'`).Scan(&legacySchema); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		return err
	}
	if legacySchema > 0 {
		if _, err := db.Exec(`INSERT OR IGNORE INTO schema_migrations(name) VALUES('001_initial.sql')`); err != nil {
			return err
		}
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		var applied int
		if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name=?`, entry.Name()).Scan(&applied); err != nil {
			return err
		}
		if applied > 0 {
			continue
		}
		columnMigrations := map[string]map[string]string{
			"002_payment_qr.sql": {
				"qr_code_base64": `ALTER TABLE payments ADD COLUMN qr_code_base64 TEXT;`,
			},
			"004_payment_config_snapshot.sql": {
				"provider_config": `ALTER TABLE payments ADD COLUMN provider_config TEXT;`,
			},
			"005_payment_transaction_metadata.sql": {
				"provider_account_id":     `ALTER TABLE payments ADD COLUMN provider_account_id TEXT NOT NULL DEFAULT '';`,
				"method":                  `ALTER TABLE payments ADD COLUMN method TEXT NOT NULL DEFAULT '';`,
				"external_transaction_id": `ALTER TABLE payments ADD COLUMN external_transaction_id TEXT NOT NULL DEFAULT '';`,
			},
		}
		if columns, ok := columnMigrations[entry.Name()]; ok {
			missing := make([]string, 0, len(columns))
			for column := range columns {
				columnExists, err := hasColumn(db, "payments", column)
				if err != nil {
					return err
				}
				if !columnExists {
					missing = append(missing, column)
				}
			}
			if len(missing) == 0 {
				if _, err := db.Exec(`INSERT INTO schema_migrations(name) VALUES(?)`, entry.Name()); err != nil {
					return err
				}
				continue
			}
			tx, err := db.Begin()
			if err != nil {
				return err
			}
			for _, column := range missing {
				if _, err := tx.Exec(columns[column]); err != nil {
					tx.Rollback()
					return fmt.Errorf("migration %s: %w", entry.Name(), err)
				}
			}
			if _, err := tx.Exec(`INSERT INTO schema_migrations(name) VALUES(?)`, entry.Name()); err != nil {
				tx.Rollback()
				return fmt.Errorf("record migration %s: %w", entry.Name(), err)
			}
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("commit migration %s: %w", entry.Name(), err)
			}
			continue
		}
		sqlText, err := fs.ReadFile(migrations, "migrations/"+entry.Name())
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(string(sqlText)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", entry.Name(), err)
		}
		if _, err = tx.Exec(`INSERT INTO schema_migrations(name) VALUES(?)`, entry.Name()); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %s: %w", entry.Name(), err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func hasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}
