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
		"migrations/001_initial.sql":    &fstest.MapFile{Data: []byte(`CREATE TABLE IF NOT EXISTS customers(id TEXT PRIMARY KEY); CREATE TABLE IF NOT EXISTS payments(id TEXT PRIMARY KEY);`)},
		"migrations/002_payment_qr.sql": &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN qr_code_base64 TEXT;`)},
	}
	if err := Migrate(db, migrations); err != nil {
		t.Fatalf("migrate legacy database: %v", err)
	}
	var applied int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != 2 {
		t.Fatalf("tracked migrations=%d, want 2", applied)
	}
	exists, err := hasColumn(db, "payments", "qr_code_base64")
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("missing QR column after migration")
	}
}

func TestMigrateRecognizesQRColumnCreatedByPriorDeployment(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE customers(id TEXT PRIMARY KEY); CREATE TABLE payments(id TEXT PRIMARY KEY, qr_code_base64 TEXT);`); err != nil {
		t.Fatal(err)
	}
	migrations := fstest.MapFS{
		"migrations/001_initial.sql":    &fstest.MapFile{Data: []byte(`CREATE TABLE IF NOT EXISTS customers(id TEXT PRIMARY KEY); CREATE TABLE IF NOT EXISTS payments(id TEXT PRIMARY KEY);`)},
		"migrations/002_payment_qr.sql": &fstest.MapFile{Data: []byte(`ALTER TABLE payments ADD COLUMN qr_code_base64 TEXT;`)},
	}
	if err := Migrate(db, migrations); err != nil {
		t.Fatalf("migrate database with prior QR column: %v", err)
	}
}
