package api

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func testServer(t *testing.T) (*Server, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+t.TempDir()+"/test.db?_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	migration, err := os.ReadFile("../../migrations/001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MASTER_USERNAME", "")
	t.Setenv("MASTER_BOOTSTRAP_PASSWORD", "")
	s, err := New(db, "")
	if err != nil {
		t.Fatal(err)
	}
	return s, db
}

func request(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestRegisterAndCreateAndConfirmPaymentIdempotently(t *testing.T) {
	s, db := testServer(t)

	reg := request(t, s, http.MethodPost, "/api/auth/register", `{"name":"Maria Silva","username":"maria","password":"senha-segura","planId":"ernestonet-30d"}`)
	if reg.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", reg.Code, reg.Body.String())
	}
	var customerID, subscriptionID string
	if err := db.QueryRow(`SELECT c.id,s.id FROM customers c JOIN subscriptions s ON s.customer_id=c.id WHERE c.username='maria'`).Scan(&customerID, &subscriptionID); err != nil {
		t.Fatal(err)
	}

	create := request(t, s, http.MethodPost, "/api/payments/create", `{"customerId":"`+customerID+`","subscriptionId":"`+subscriptionID+`","planId":"ernestonet-30d"}`)
	if create.Code != http.StatusCreated {
		t.Fatalf("create payment status=%d body=%s", create.Code, create.Body.String())
	}
	var paymentID string
	if err := db.QueryRow(`SELECT id FROM payments WHERE customer_id=?`, customerID).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	confirmBody := `{"paymentId":"` + paymentID + `","txid":"tx-test"}`
	confirm := request(t, s, http.MethodPost, "/api/payments/confirm", confirmBody)
	if confirm.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirm.Code, confirm.Body.String())
	}
	second := request(t, s, http.MethodPost, "/api/payments/confirm", confirmBody)
	if second.Code != http.StatusOK {
		t.Fatalf("second confirm status=%d body=%s", second.Code, second.Body.String())
	}
	var status, customerStatus string
	if err := db.QueryRow(`SELECT status FROM payments WHERE id=?`, paymentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT status FROM customers WHERE id=?`, customerID).Scan(&customerStatus); err != nil {
		t.Fatal(err)
	}
	if status != "CONFIRMED" || customerStatus != "ACTIVE" {
		t.Fatalf("unexpected statuses payment=%s customer=%s", status, customerStatus)
	}
}

func TestHealthAndPlan(t *testing.T) {
	s, _ := testServer(t)
	health := request(t, s, http.MethodGet, "/api/health", "")
	if health.Code != http.StatusOK {
		t.Fatalf("health status=%d body=%s", health.Code, health.Body.String())
	}
	plans := request(t, s, http.MethodGet, "/api/plans", "")
	if plans.Code != http.StatusOK || !strings.Contains(plans.Body.String(), "ernestonet-30d") {
		t.Fatalf("plans status=%d body=%s", plans.Code, plans.Body.String())
	}
}
