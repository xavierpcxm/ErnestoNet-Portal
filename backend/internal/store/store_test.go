package store

import (
	"database/sql"
	"testing"
	"testing/fstest"

	_ "modernc.org/sqlite"
)

func TestMigrateTracksLegacySchemaAndAddsMissingPaymentQR(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE customers(id TEXT PRIMARY KEY); CREATE TABLE payments(id TEXT PRIMARY KEY);`); err != nil {
		t.Fatal(err)
	}
	migrations := fstest.MapFS{
		"migrations/001_initial.sql":                      &fstest.MapFile{Data: []byte(`CREATE TABLE IF NOT EXISTS customers(id TEXT PRIMARY KEY); CREATE TABLE IF NOT EXISTS payments(id TEXT PRIMARY KEY);`)},
		"migrations/002_payment_qr.sql":                   &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN qr_code_base64 TEXT;`)},
		"migrations/003_payment_provider_settings.sql":    &fstest.MapFile{Data: []byte(`CREATE TABLE IF NOT EXISTS payment_settings(id INTEGER PRIMARY KEY, active_provider TEXT NOT NULL, encrypted_configs TEXT NOT NULL);`)},
		"migrations/004_payment_config_snapshot.sql":      &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN provider_config TEXT;`)},
		"migrations/005_payment_transaction_metadata.sql": &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN provider_account_id TEXT NOT NULL DEFAULT ''; ALTER TABLE payments ADD COLUMN method TEXT NOT NULL DEFAULT ''; ALTER TABLE payments ADD COLUMN external_transaction_id TEXT NOT NULL DEFAULT '';`)},
	}
	if err := Migrate(db, migrations); err != nil {
		t.Fatalf("migrate legacy database: %v", err)
	}
	var applied int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 5 {
		t.Fatalf("tracked migrations=%d, want 5", applied)
	}
	exists, err := hasColumn(db, "payments", "qr_code_base64")
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("missing QR column after migration")
	}
	exists, err = hasColumn(db, "payments", "provider_config")
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("missing payment provider snapshot column after migration")
	}
	for _, column := range []string{"provider_account_id", "method", "external_transaction_id"} {
		exists, err = hasColumn(db, "payments", column)
		if err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("missing %s column after migration", column)
		}
	}
}

func TestMigrateRecognizesPaymentColumnsCreatedByPriorDeployment(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE customers(id TEXT PRIMARY KEY); CREATE TABLE payments(
		id TEXT PRIMARY KEY, qr_code_base64 TEXT, provider_account_id TEXT, method TEXT
	);`); err != nil {
		t.Fatal(err)
	}
	migrations := fstest.MapFS{
		"migrations/001_initial.sql":                      &fstest.MapFile{Data: []byte(`CREATE TABLE IF NOT EXISTS customers(id TEXT PRIMARY KEY); CREATE TABLE IF NOT EXISTS payments(id TEXT PRIMARY KEY);`)},
		"migrations/002_payment_qr.sql":                   &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN qr_code_base64 TEXT;`)},
		"migrations/003_payment_provider_settings.sql":    &fstest.MapFile{Data: []byte(`CREATE TABLE IF NOT EXISTS payment_settings(id INTEGER PRIMARY KEY, active_provider TEXT NOT NULL, encrypted_configs TEXT NOT NULL);`)},
		"migrations/004_payment_config_snapshot.sql":      &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN provider_config TEXT;`)},
		"migrations/005_payment_transaction_metadata.sql": &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN provider_account_id TEXT NOT NULL DEFAULT ''; ALTER TABLE payments ADD COLUMN method TEXT NOT NULL DEFAULT ''; ALTER TABLE payments ADD COLUMN external_transaction_id TEXT NOT NULL DEFAULT '';`)},
	}
	if err := Migrate(db, migrations); err != nil {
		t.Fatalf("migrate database with prior payment columns: %v", err)
	}
	exists, err := hasColumn(db, "payments", "external_transaction_id")
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("missing external transaction ID after partial metadata migration")
	}
}
