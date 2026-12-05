package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"ernestonet/backend/internal/payment"
	"ernestonet/backend/internal/routeros"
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
	for _, name := range []string{"002_payment_qr.sql", "003_payment_provider_settings.sql", "004_payment_config_snapshot.sql", "005_payment_transaction_metadata.sql"} {
		migration, err = os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MASTER_USERNAME", "")
	t.Setenv("MASTER_BOOTSTRAP_PASSWORD", "")
	t.Setenv("ROUTEROS_URL", "")
	t.Setenv("ROUTEROS_USERNAME", "")
	t.Setenv("ROUTEROS_PASSWORD", "")
	t.Setenv("PAYMENT_PROVIDER", "")
	t.Setenv("MERCADOPAGO_ACCESS_TOKEN", "")
	t.Setenv("PAYMENT_CONFIG_ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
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

func fakeRouterOS(t *testing.T) (*routeros.Client, *[]string) {
	t.Helper()
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rest/ip/hotspot/user":
			_, _ = w.Write([]byte(`[{".id":"*1","name":"` + r.URL.Query().Get("name") + `","disabled":"yes"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/rest/ip/hotspot/active":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/rest/ip/hotspot/user/"):
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode RouterOS user update: %v", err)
			}
			if body["disabled"] != "yes" && body["disabled"] != "no" {
				t.Errorf("invalid disabled value sent to RouterOS: %q", body["disabled"])
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && (strings.HasPrefix(r.URL.Path, "/rest/ip/hotspot/active/") || strings.HasPrefix(r.URL.Path, "/rest/ip/hotspot/user/")):
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected RouterOS request", http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return routeros.NewClient(server.URL, "api-user", "api-password", server.Client()), &calls
}

type fakePaymentProvider struct {
	intent        payment.Intent
	name          string
	verifyStatus  string
	verifyCalls   int
	verifiedProof payment.Proof
}

func (p *fakePaymentProvider) Name() string {
	if p.name != "" {
		return p.name
	}
	return "test-provider"
}
func (p *fakePaymentProvider) CreateCharge(_ context.Context, intent payment.Intent) (payment.Charge, error) {
	p.intent = intent
	return payment.Charge{Reference: "external-payment-1", QRText: "pix-copy-paste", QRBase64: "cXItY29kZQ=="}, nil
}
func (p *fakePaymentProvider) Verify(_ context.Context, reference string, proof payment.Proof) (payment.Verification, error) {
	p.verifyCalls++
	p.verifiedProof = proof
	method := ""
	if p.Name() == "infinitepay" {
		method = "pix"
	}
	status := p.verifyStatus
	if status == "" {
		status = "approved"
	}
	return payment.Verification{
		Reference: reference, Status: status, AmountCents: p.intent.AmountCents,
		ExternalRef: p.intent.ID, ExternalTransactionID: proof.TransactionNSU,
		Method: method, Currency: "BRL",
	}, nil
}
func (p *fakePaymentProvider) CheckCredentials(context.Context) error { return nil }
func (p *fakePaymentProvider) TestConnection(context.Context) payment.ConnectionTest {
	return payment.ConnectionTest{Connected: true, NetworkChecked: true, Message: "connected"}
}

func TestRegisterAndCreateAndConfirmPaymentIdempotently(t *testing.T) {
	s, db := testServer(t)
	provider := &fakePaymentProvider{}
	s.payment = provider
	s.router, _ = fakeRouterOS(t)

	reg := request(t, s, http.MethodPost, "/api/auth/register", `{"name":"Maria Silva","username":"maria","email":"maria@example.com","password":"senha-segura","planId":"ernestonet-30d"}`)
	if reg.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", reg.Code, reg.Body.String())
	}
	customerCookie := reg.Result().Cookies()[0]
	var customerID, subscriptionID string
	if err := db.QueryRow(`SELECT c.id,s.id FROM customers c JOIN subscriptions s ON s.customer_id=c.id WHERE c.username='maria'`).Scan(&customerID, &subscriptionID); err != nil {
		t.Fatal(err)
	}

	_, err := db.Exec(`UPDATE plans SET price_cents=1250 WHERE id='ernestonet-30d'`)
	if err != nil {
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
	confirm := requestWithCookie(t, s, http.MethodPost, "/api/customer/payments/"+paymentID+"/check", "", customerCookie, "")
	if confirm.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirm.Code, confirm.Body.String())
	}
	second := requestWithCookie(t, s, http.MethodPost, "/api/customer/payments/"+paymentID+"/check", "", customerCookie, "")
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
	var qr string
	if err := db.QueryRow(`SELECT qr_code_base64 FROM payments WHERE id=?`, paymentID).Scan(&qr); err != nil || qr != "cXItY29kZQ==" {
		t.Fatalf("QR code not persisted: qr=%q err=%v", qr, err)
	}
}

func TestInfinitePayWebhookVerifiesWithProviderBeforeActivatingCustomer(t *testing.T) {
	s, db := testServer(t)
	provider := &fakePaymentProvider{name: "infinitepay"}
	s.payment = provider
	s.router, _ = fakeRouterOS(t)
	registration := request(t, s, http.MethodPost, "/api/auth/register",
		`{"name":"Cliente Webhook","username":"cliente.webhook","password":"senha-cliente-webhook"}`)
	if registration.Code != http.StatusCreated {
		t.Fatalf("registration status=%d body=%s", registration.Code, registration.Body.String())
	}
	var customerID, subscriptionID string
	if err := db.QueryRow(`SELECT c.id,s.id FROM customers c JOIN subscriptions s ON s.customer_id=c.id
		WHERE c.username='cliente.webhook'`).Scan(&customerID, &subscriptionID); err != nil {
		t.Fatal(err)
	}
	const paymentID = "pay-infinitepay-webhook"
	provider.intent = payment.Intent{ID: paymentID, AmountCents: 2499}
	if _, err := db.Exec(`INSERT INTO payments(id,customer_id,subscription_id,plan_id,provider,provider_reference,
		amount_cents,status,method) VALUES(?,?,?,'ernestonet-30d','infinitepay',?,2499,'PENDING','hosted_checkout')`,
		paymentID, customerID, subscriptionID, paymentID); err != nil {
		t.Fatal(err)
	}
	webhook := request(t, s, http.MethodPost, "/api/webhooks/infinitepay",
		`{"order_nsu":"pay-infinitepay-webhook","transaction_nsu":"tx-123","invoice_slug":"invoice-456","paid":true}`)
	if webhook.Code != http.StatusOK || !strings.Contains(webhook.Body.String(), `"status":"CONFIRMED"`) {
		t.Fatalf("webhook confirmation status=%d body=%s", webhook.Code, webhook.Body.String())
	}
	if provider.verifyCalls != 1 || provider.verifiedProof.TransactionNSU != "tx-123" ||
		provider.verifiedProof.Slug != "invoice-456" {
		t.Fatalf("webhook did not pass proof to provider verification: calls=%d proof=%+v",
			provider.verifyCalls, provider.verifiedProof)
	}
	var paymentStatus, method, customerStatus string
	if err := db.QueryRow(`SELECT status,method FROM payments WHERE id=?`, paymentID).
		Scan(&paymentStatus, &method); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT status FROM customers WHERE id=?`, customerID).Scan(&customerStatus); err != nil {
		t.Fatal(err)
	}
	if paymentStatus != "CONFIRMED" || method != "pix" || customerStatus != "ACTIVE" {
		t.Fatalf("webhook did not persist verified activation: payment=%s method=%s customer=%s",
			paymentStatus, method, customerStatus)
	}
}

func TestInfinitePayWebhookDoesNotTrustPaidFlagInPayload(t *testing.T) {
	s, db := testServer(t)
	provider := &fakePaymentProvider{name: "infinitepay", verifyStatus: "pending"}
	s.payment = provider
	registration := request(t, s, http.MethodPost, "/api/auth/register",
		`{"name":"Cliente Pendente","username":"cliente.pendente","password":"senha-cliente-pendente"}`)
	if registration.Code != http.StatusCreated {
		t.Fatalf("registration status=%d body=%s", registration.Code, registration.Body.String())
	}
	var customerID, subscriptionID string
	if err := db.QueryRow(`SELECT c.id,s.id FROM customers c JOIN subscriptions s ON s.customer_id=c.id
		WHERE c.username='cliente.pendente'`).Scan(&customerID, &subscriptionID); err != nil {
		t.Fatal(err)
	}
	const paymentID = "pay-infinitepay-pending-webhook"
	provider.intent = payment.Intent{ID: paymentID, AmountCents: 2499}
	if _, err := db.Exec(`INSERT INTO payments(id,customer_id,subscription_id,plan_id,provider,provider_reference,
		amount_cents,status,method) VALUES(?,?,?,'ernestonet-30d','infinitepay',?,2499,'PENDING','hosted_checkout')`,
		paymentID, customerID, subscriptionID, paymentID); err != nil {
		t.Fatal(err)
	}
	webhook := request(t, s, http.MethodPost, "/api/webhooks/infinitepay",
		`{"order_nsu":"pay-infinitepay-pending-webhook","transaction_nsu":"tx-pending","invoice_slug":"invoice-pending","paid":true}`)
	if webhook.Code != http.StatusOK || !strings.Contains(webhook.Body.String(), `"status":"PENDING"`) {
		t.Fatalf("unverified webhook status=%d body=%s", webhook.Code, webhook.Body.String())
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM payments WHERE id=?`, paymentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "PENDING" || provider.verifyCalls != 1 {
		t.Fatalf("webhook trusted its payload instead of provider verification: payment=%s verifyCalls=%d",
			status, provider.verifyCalls)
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
	for _, name := range []string{"002_payment_qr.sql", "003_payment_provider_settings.sql", "004_payment_config_snapshot.sql", "005_payment_transaction_metadata.sql"} {
		migration, err = os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MASTER_USERNAME", "test-admin")
	t.Setenv("MASTER_BOOTSTRAP_PASSWORD", "test-only-admin-password")
	t.Setenv("PAYMENT_PROVIDER", "")
	t.Setenv("MERCADOPAGO_ACCESS_TOKEN", "")
	t.Setenv("PAYMENT_CONFIG_ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	s, err := New(db, "")
	if err != nil {
		t.Fatal(err)
	}
	login := request(t, s, http.MethodPost, "/api/admin/login", `{"username":"test-admin","password":"test-only-admin-password"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("admin login status=%d body=%s", login.Code, login.Body.String())
	}
	cookies := login.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("admin login did not issue a session cookie")
	}
	priceUpdate := requestWithCookie(t, s, http.MethodPatch, "/api/admin/plans/ernestonet-30d",
		`{"priceCents":2499}`, cookies[0], "")
	if priceUpdate.Code != http.StatusOK {
		t.Fatalf("admin plan price update status=%d body=%s", priceUpdate.Code, priceUpdate.Body.String())
	}
	var storedPrice int64
	if err := db.QueryRow(`SELECT price_cents FROM plans WHERE id='ernestonet-30d'`).Scan(&storedPrice); err != nil {
		t.Fatal(err)
	}
	if storedPrice != 2499 {
		t.Fatalf("plan price was not persisted: got %d cents", storedPrice)
	}
	invalidPrice := requestWithCookie(t, s, http.MethodPatch, "/api/admin/plans/ernestonet-30d",
		`{"priceCents":-1}`, cookies[0], "")
	if invalidPrice.Code != http.StatusBadRequest {
		t.Fatalf("negative plan price was accepted: status=%d", invalidPrice.Code)
	}
	me := requestWithCookie(t, s, http.MethodGet, "/api/auth/me", "", cookies[0], "")
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), `"role":"MASTER"`) {
		t.Fatalf("admin identity status=%d body=%s", me.Code, me.Body.String())
	}
	records := requestWithCookie(t, s, http.MethodGet, "/api/admin/records", "", cookies[0], "")
	if records.Code != http.StatusOK || !strings.Contains(records.Body.String(), `"customers":[]`) {
		t.Fatalf("admin records status=%d body=%s", records.Code, records.Body.String())
	}
	if strings.Contains(records.Body.String(), "Marina") || strings.Contains(records.Body.String(), ".demo") {
		t.Fatalf("admin records contain sample data: %s", records.Body.String())
	}
	integrations := requestWithCookie(t, s, http.MethodGet, "/api/admin/integrations", "", cookies[0], "")
	if integrations.Code != http.StatusOK || !strings.Contains(integrations.Body.String(), `"payments":{"availableProviders":{"infinitepay":true,"mercadopago":true}`) {
		t.Fatalf("integration readiness status=%d body=%s", integrations.Code, integrations.Body.String())
	}
	t.Setenv("PAYMENT_CONFIG_ENCRYPTION_KEY", "")
	settings := requestWithCookie(t, s, http.MethodPut, "/api/admin/payment-settings",
		`{"provider":"infinitepay","credentials":{"handle":"merchant-handle-private","publicURL":"https://portal.example"}}`, cookies[0], "")
	if settings.Code != http.StatusServiceUnavailable {
		t.Fatalf("payment credentials were accepted without an encryption key: status=%d body=%s", settings.Code, settings.Body.String())
	}
	t.Setenv("PAYMENT_CONFIG_ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	settings = requestWithCookie(t, s, http.MethodPut, "/api/admin/payment-settings",
		`{"provider":"infinitepay","credentials":{"handle":"merchant-handle-private"},"methods":[]}`, cookies[0], "")
	if settings.Code != http.StatusOK || !strings.Contains(settings.Body.String(), `"configured":false`) {
		t.Fatalf("InfinitePay credentials should save before the public URL is configured: status=%d body=%s", settings.Code, settings.Body.String())
	}
	activate := requestWithCookie(t, s, http.MethodPost, "/api/admin/payment-settings/activate",
		`{"provider":"infinitepay"}`, cookies[0], "")
	if activate.Code != http.StatusConflict || !strings.Contains(activate.Body.String(), "URL pública HTTPS") {
		t.Fatalf("incomplete InfinitePay configuration was activated: status=%d body=%s", activate.Code, activate.Body.String())
	}
	settings = requestWithCookie(t, s, http.MethodPut, "/api/admin/payment-settings",
		`{"provider":"infinitepay","credentials":{"handle":"merchant-handle-private","publicURL":"https://portal.example","apiKey":"inchk_unit-test-secret"},"methods":[]}`, cookies[0], "")
	if settings.Code != http.StatusOK || !strings.Contains(settings.Body.String(), `"configured":true`) {
		t.Fatalf("payment settings update status=%d body=%s", settings.Code, settings.Body.String())
	}
	var encryptedConfig string
	if err := db.QueryRow(`SELECT encrypted_configs FROM payment_settings WHERE id=1`).Scan(&encryptedConfig); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encryptedConfig, "merchant-handle-private") || strings.Contains(encryptedConfig, "inchk_unit-test-secret") {
		t.Fatalf("payment credentials were stored as plaintext: %s", encryptedConfig)
	}
	settings = requestWithCookie(t, s, http.MethodGet, "/api/admin/payment-settings", "", cookies[0], "")
	if settings.Code != http.StatusOK || !strings.Contains(settings.Body.String(), `"activeProvider":""`) ||
		!strings.Contains(settings.Body.String(), `"handle":"merchant-handle-private"`) ||
		!strings.Contains(settings.Body.String(), `"id":"pix","name":"PIX","selectable":true,"defaultEnabled":true,"enabled":true`) ||
		strings.Contains(settings.Body.String(), "inchk_unit-test-secret") {
		t.Fatalf("payment settings retrieval status=%d body=%s", settings.Code, settings.Body.String())
	}
	settings = requestWithCookie(t, s, http.MethodPut, "/api/admin/payment-settings",
		`{"provider":"infinitepay","credentials":{},"methods":[]}`, cookies[0], "")
	if settings.Code != http.StatusOK {
		t.Fatalf("disabling InfinitePay PIX status=%d body=%s", settings.Code, settings.Body.String())
	}
	settings = requestWithCookie(t, s, http.MethodGet, "/api/admin/payment-settings", "", cookies[0], "")
	if settings.Code != http.StatusOK ||
		!strings.Contains(settings.Body.String(), `"id":"credit_card","name":"Cartão de crédito (sempre habilitado)","selectable":false,"defaultEnabled":true,"enabled":true`) ||
		!strings.Contains(settings.Body.String(), `"id":"pix","name":"PIX","selectable":true,"defaultEnabled":true,"enabled":false`) {
		t.Fatalf("InfinitePay payment method settings not respected: status=%d body=%s", settings.Code, settings.Body.String())
	}
	connectionTest := requestWithCookie(t, s, http.MethodPost, "/api/admin/payment-settings/test",
		`{"provider":"infinitepay","credentials":{"handle":"merchant-handle-private","publicURL":"https://portal.example"}}`, cookies[0], "")
	if connectionTest.Code != http.StatusOK || !strings.Contains(connectionTest.Body.String(), `"networkChecked":false`) {
		t.Fatalf("InfinitePay connection test status=%d body=%s", connectionTest.Code, connectionTest.Body.String())
	}
	activate = requestWithCookie(t, s, http.MethodPost, "/api/admin/payment-settings/activate",
		`{"provider":"infinitepay"}`, cookies[0], "")
	if activate.Code != http.StatusOK || !strings.Contains(activate.Body.String(), `"activeProvider":"infinitepay"`) {
		t.Fatalf("payment provider activation status=%d body=%s", activate.Code, activate.Body.String())
	}
	settings = requestWithCookie(t, s, http.MethodGet, "/api/admin/payment-settings", "", cookies[0], "")
	if settings.Code != http.StatusOK || !strings.Contains(settings.Body.String(), `"activeProvider":"infinitepay"`) {
		t.Fatalf("active provider not returned: status=%d body=%s", settings.Code, settings.Body.String())
	}
	if !strings.Contains(settings.Body.String(), `"id":"efi"`) ||
		!strings.Contains(settings.Body.String(), `"implemented":false`) {
		t.Fatalf("unimplemented providers were not clearly marked: %s", settings.Body.String())
	}
	if provider, _, configured, err := s.configuredPaymentProvider(); err != nil || !configured || provider.Name() != "infinitepay" {
		t.Fatalf("active provider not loaded: provider=%v configured=%v err=%v", provider, configured, err)
	}
	options := request(t, s, http.MethodGet, "/api/payments/options", "")
	if options.Code != http.StatusOK || !strings.Contains(options.Body.String(), `"id":"hosted_checkout"`) {
		t.Fatalf("active payment methods status=%d body=%s", options.Code, options.Body.String())
	}
	offlineCustomer := request(t, s, http.MethodPost, "/api/auth/register",
		`{"name":"Cliente Pendente","username":"cliente.pendente.offline","password":"senha-cliente-pendente"}`)
	if offlineCustomer.Code != http.StatusCreated {
		t.Fatalf("offline customer registration status=%d body=%s", offlineCustomer.Code, offlineCustomer.Body.String())
	}
	var offlineCustomerID string
	if err := db.QueryRow(`SELECT id FROM customers WHERE username='cliente.pendente.offline'`).Scan(&offlineCustomerID); err != nil {
		t.Fatal(err)
	}
	offlineDelete := requestWithCookie(t, s, http.MethodDelete, "/api/admin/customers/"+offlineCustomerID, "", cookies[0], "")
	if offlineDelete.Code != http.StatusNoContent {
		t.Fatalf("pending customer deletion without RouterOS status=%d body=%s", offlineDelete.Code, offlineDelete.Body.String())
	}
	activeOfflineCustomer := request(t, s, http.MethodPost, "/api/auth/register",
		`{"name":"Cliente Ativo Offline","username":"cliente.ativo.offline","password":"senha-cliente-ativo"}`)
	if activeOfflineCustomer.Code != http.StatusCreated {
		t.Fatalf("active offline customer registration status=%d body=%s", activeOfflineCustomer.Code, activeOfflineCustomer.Body.String())
	}
	var activeOfflineCustomerID string
	if err := db.QueryRow(`SELECT id FROM customers WHERE username='cliente.ativo.offline'`).Scan(&activeOfflineCustomerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE customers SET status='ACTIVE' WHERE id=?`, activeOfflineCustomerID); err != nil {
		t.Fatal(err)
	}
	activeOfflineDelete := requestWithCookie(t, s, http.MethodDelete, "/api/admin/customers/"+activeOfflineCustomerID, "", cookies[0], "")
	if activeOfflineDelete.Code != http.StatusServiceUnavailable ||
		!strings.Contains(activeOfflineDelete.Body.String(), "só é seguro remover clientes pendentes") {
		t.Fatalf("active customer was deleted without RouterOS: status=%d body=%s",
			activeOfflineDelete.Code, activeOfflineDelete.Body.String())
	}
	customer := request(t, s, http.MethodPost, "/api/auth/register", `{"name":"Cliente Teste","username":"cliente.teste","password":"senha-cliente-teste"}`)
	if customer.Code != http.StatusCreated {
		t.Fatalf("customer registration status=%d body=%s", customer.Code, customer.Body.String())
	}
	var customerID string
	if err := db.QueryRow(`SELECT id FROM customers WHERE username='cliente.teste'`).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	s.router, _ = fakeRouterOS(t)
	if _, err := db.Exec(`INSERT INTO devices(id,customer_id,mac_address,name) VALUES('device-test',?,'AA:BB:CC:DD:EE:FF','Celular')`, customerID); err != nil {
		t.Fatal(err)
	}
	records = requestWithCookie(t, s, http.MethodGet, "/api/admin/records", "", cookies[0], "")
	if records.Code != http.StatusOK || !strings.Contains(records.Body.String(), `"deviceCount":1`) ||
		!strings.Contains(records.Body.String(), "AA:BB:CC:DD:EE:FF") {
		t.Fatalf("customer devices were not included in real records: status=%d body=%s", records.Code, records.Body.String())
	}
	block := requestWithCookie(t, s, http.MethodPatch, "/api/admin/customers/"+customerID+"/block", `{"blocked":true}`, cookies[0], "")
	if block.Code != http.StatusOK || !strings.Contains(block.Body.String(), `"status":"BLOCKED"`) {
		t.Fatalf("block customer status=%d body=%s", block.Code, block.Body.String())
	}
	unblock := requestWithCookie(t, s, http.MethodPatch, "/api/admin/customers/"+customerID+"/block", `{"blocked":false}`, cookies[0], "")
	if unblock.Code != http.StatusOK || !strings.Contains(unblock.Body.String(), `"status":"PENDING"`) {
		t.Fatalf("unblock customer status=%d body=%s", unblock.Code, unblock.Body.String())
	}
	removed := requestWithCookie(t, s, http.MethodDelete, "/api/admin/customers/"+customerID, "", cookies[0], "")
	if removed.Code != http.StatusNoContent {
		t.Fatalf("delete customer status=%d body=%s", removed.Code, removed.Body.String())
	}
	var customerCount, deviceCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM customers WHERE id=?`, customerID).Scan(&customerCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM devices WHERE customer_id=?`, customerID).Scan(&deviceCount); err != nil {
		t.Fatal(err)
	}
	if customerCount != 0 || deviceCount != 0 {
		t.Fatalf("customer deletion did not remove related data: customers=%d devices=%d", customerCount, deviceCount)
	}
	deactivate := requestWithCookie(t, s, http.MethodPost, "/api/admin/payment-settings/activate",
		`{"provider":""}`, cookies[0], "")
	if deactivate.Code != http.StatusOK || !strings.Contains(deactivate.Body.String(), `"activeProvider":""`) {
		t.Fatalf("provider deactivation status=%d body=%s", deactivate.Code, deactivate.Body.String())
	}
	options = request(t, s, http.MethodGet, "/api/payments/options", "")
	if options.Code != http.StatusOK || !strings.Contains(options.Body.String(), `"methods":[]`) {
		t.Fatalf("disabled provider still offered payment methods: status=%d body=%s", options.Code, options.Body.String())
	}
	customerLogin := request(t, s, http.MethodPost, "/api/customer/login", `{"username":"test-admin","password":"test-only-admin-password"}`)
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

func TestExpiredSubscriptionIsBlockedBeforeLocalExpiry(t *testing.T) {
	s, db := testServer(t)
	reg := request(t, s, http.MethodPost, "/api/auth/register",
		`{"name":"Cliente Expirado","username":"cliente.expirado","password":"senha-expirada","planId":"ernestonet-30d"}`)
	if reg.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", reg.Code, reg.Body.String())
	}
	var customerID, subscriptionID string
	if err := db.QueryRow(`SELECT c.id,s.id FROM customers c JOIN subscriptions s ON s.customer_id=c.id WHERE c.username='cliente.expirado'`).Scan(&customerID, &subscriptionID); err != nil {
		t.Fatal(err)
	}
	_, err := db.Exec(`UPDATE customers SET status='ACTIVE' WHERE id=?`, customerID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`UPDATE subscriptions SET status='ACTIVE',expires_at='2000-01-01T00:00:00Z' WHERE id=?`, subscriptionID)
	if err != nil {
		t.Fatal(err)
	}
	router, calls := fakeRouterOS(t)
	s.router = router
	count, err := s.expireSubscriptionsNow(context.Background())
	if err != nil {
		t.Fatalf("expire subscription: %v", err)
	}
	if count != 1 {
		t.Fatalf("expired count=%d, want 1", count)
	}
	var subscriptionStatus, customerStatus string
	if err := db.QueryRow(`SELECT status FROM subscriptions WHERE id=?`, subscriptionID).Scan(&subscriptionStatus); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT status FROM customers WHERE id=?`, customerID).Scan(&customerStatus); err != nil {
		t.Fatal(err)
	}
	if subscriptionStatus != "EXPIRED" || customerStatus != "EXPIRED" {
		t.Fatalf("unexpected expiry statuses subscription=%s customer=%s", subscriptionStatus, customerStatus)
	}
	if len(*calls) < 3 || !strings.Contains((*calls)[1], "/ip/hotspot/user/") {
		t.Fatalf("RouterOS was not asked to block before updating local expiry: calls=%v", *calls)
	}
}

func TestExpiryDoesNotMarkCustomersWhenRouterOSIsUnconfigured(t *testing.T) {
	s, db := testServer(t)
	_, err := db.Exec(`INSERT INTO customers(id,name,username,password_hash,status) VALUES('customer-expire','Expired','expire-user','hash','ACTIVE')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO subscriptions(id,customer_id,plan_id,status,starts_at,expires_at) VALUES('subscription-expire','customer-expire','ernestonet-30d','ACTIVE','2000-01-01T00:00:00Z','2000-01-02T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.expireSubscriptionsNow(context.Background()); err == nil {
		t.Fatal("expiration succeeded without RouterOS")
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM subscriptions WHERE id='subscription-expire'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "ACTIVE" {
		t.Fatalf("subscription status changed without RouterOS block: %s", status)
	}
}
