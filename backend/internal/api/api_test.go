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
	return requestWithCookie(t, s, method, path, body, nil, "")
}

func requestWithCookie(t *testing.T, s *Server, method, path, body string, cookie *http.Cookie, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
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
	customerCookie := reg.Result().Cookies()[0]
	var customerID, subscriptionID string
	if err := db.QueryRow(`SELECT c.id,s.id FROM customers c JOIN subscriptions s ON s.customer_id=c.id WHERE c.username='maria'`).Scan(&customerID, &subscriptionID); err != nil {
		t.Fatal(err)
	}

	create := requestWithCookie(t, s, http.MethodPost, "/api/payments/create", `{"planId":"ernestonet-30d"}`, customerCookie, "")
	if create.Code != http.StatusCreated {
		t.Fatalf("create payment status=%d body=%s", create.Code, create.Body.String())
	}
	var paymentID string
	if err := db.QueryRow(`SELECT id FROM payments WHERE customer_id=?`, customerID).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	confirmBody := `{"paymentId":"` + paymentID + `","txid":"tx-test"}`
	t.Setenv("INFINITEPAY_WEBHOOK_SECRET", "test-secret")
	confirm := requestWithCookie(t, s, http.MethodPost, "/api/payments/confirm", confirmBody, nil, "Bearer test-secret")
	if confirm.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirm.Code, confirm.Body.String())
	}
	second := requestWithCookie(t, s, http.MethodPost, "/api/payments/confirm", confirmBody, nil, "Bearer test-secret")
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

func TestCustomerSessionOnlyReturnsOwnProfileAndCannotOpenAdminDashboard(t *testing.T) {
	s, _ := testServer(t)
	first := request(t, s, http.MethodPost, "/api/auth/register", `{"name":"Cliente Um","username":"cliente.um","password":"senha-cliente-um"}`)
	second := request(t, s, http.MethodPost, "/api/auth/register", `{"name":"Cliente Dois","username":"cliente.dois","password":"senha-cliente-dois"}`)
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("registration statuses=%d,%d", first.Code, second.Code)
	}
	customerCookie := first.Result().Cookies()[0]
	profile := requestWithCookie(t, s, http.MethodGet, "/api/customer/me", "", customerCookie, "")
	if profile.Code != http.StatusOK || !strings.Contains(profile.Body.String(), "Cliente Um") {
		t.Fatalf("own profile status=%d body=%s", profile.Code, profile.Body.String())
	}
	if strings.Contains(profile.Body.String(), "Cliente Dois") {
		t.Fatalf("customer profile leaked another customer's data: %s", profile.Body.String())
	}
	adminDashboard := requestWithCookie(t, s, http.MethodGet, "/api/admin/dashboard", "", customerCookie, "")
	if adminDashboard.Code != http.StatusUnauthorized {
		t.Fatalf("customer session accessed admin dashboard: status=%d body=%s", adminDashboard.Code, adminDashboard.Body.String())
	}
	adminIdentity := requestWithCookie(t, s, http.MethodGet, "/api/auth/me", "", customerCookie, "")
	if adminIdentity.Code != http.StatusUnauthorized {
		t.Fatalf("customer session authenticated as admin: status=%d", adminIdentity.Code)
	}
}

func TestAdministratorLoginHasSeparateCredentialsAndSession(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+t.TempDir()+"/admin-test.db?_pragma=foreign_keys(ON)")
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
	t.Setenv("MASTER_USERNAME", "bombeirogm")
	t.Setenv("MASTER_BOOTSTRAP_PASSWORD", "ernestogmmaster1908")
	s, err := New(db, "")
	if err != nil {
		t.Fatal(err)
	}
	login := request(t, s, http.MethodPost, "/api/admin/login", `{"username":"bombeirogm","password":"ernestogmmaster1908"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("admin login status=%d body=%s", login.Code, login.Body.String())
	}
	cookies := login.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("admin login did not issue a session cookie")
	}
	me := requestWithCookie(t, s, http.MethodGet, "/api/auth/me", "", cookies[0], "")
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), `"role":"MASTER"`) {
		t.Fatalf("admin identity status=%d body=%s", me.Code, me.Body.String())
	}
	customerLogin := request(t, s, http.MethodPost, "/api/customer/login", `{"username":"bombeirogm","password":"ernestogmmaster1908"}`)
	if customerLogin.Code != http.StatusUnauthorized {
		t.Fatalf("admin credentials were accepted as customer credentials: status=%d", customerLogin.Code)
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
