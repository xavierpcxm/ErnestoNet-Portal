package payment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMercadoPagoPIXCreateAndVerification(t *testing.T) {
	var externalReference string
	var idempotencyKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("missing bearer token")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/payments":
			idempotencyKey = r.Header.Get("X-Idempotency-Key")
			var body struct {
				Amount    float64 `json:"transaction_amount"`
				Method    string  `json:"payment_method_id"`
				Reference string  `json:"external_reference"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Amount != 24.99 || body.Method != "pix" {
				t.Errorf("unexpected PIX request: %+v", body)
			}
			externalReference = body.Reference
			_, _ = w.Write([]byte(`{"id":12345,"status":"pending","external_reference":"payment-local","transaction_details":{"qr_code":"PIX-PAYLOAD","qr_code_base64":"cXJjb2Rl"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/payments/12345":
			_, _ = w.Write([]byte(`{"id":12345,"status":"approved","external_reference":"payment-local","transaction_amount":24.99,"currency_id":"BRL"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider := NewMercadoPago("test-token", server.Client())
	provider.baseURL = server.URL
	intent := Intent{ID: "payment-local", AmountCents: 2499, Description: "Plano 30 dias", PayerEmail: "cliente@example.com"}
	charge, err := provider.CreateCharge(context.Background(), intent)
	if err != nil {
		t.Fatal(err)
	}
	if charge.Reference != "12345" || charge.QRText != "PIX-PAYLOAD" || charge.QRBase64 != "cXJjb2Rl" {
		t.Fatalf("unexpected charge response: %+v", charge)
	}
	if externalReference != intent.ID || idempotencyKey == "" {
		t.Fatalf("external reference/idempotency key missing: %q %q", externalReference, idempotencyKey)
	}
	verification, err := provider.Verify(context.Background(), charge.Reference, Proof{})
	if err != nil {
		t.Fatal(err)
	}
	if verification.Status != "approved" || verification.AmountCents != intent.AmountCents ||
		verification.ExternalRef != intent.ID || verification.Currency != "BRL" {
		t.Fatalf("unexpected verification: %+v", verification)
	}
}

func TestMercadoPagoRequiresEmailForPIX(t *testing.T) {
	provider := NewMercadoPago("test-token", nil)
	if _, err := provider.CreateCharge(context.Background(), Intent{ID: "p1", AmountCents: 100}); err == nil {
		t.Fatal("expected missing payer email to fail")
	}
}

func TestMercadoPagoConnectionTestCallsAuthenticatedAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/me" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected credential test request: path=%s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":123}`))
	}))
	defer server.Close()
	provider := NewMercadoPago("test-token", server.Client())
	provider.baseURL = server.URL
	result := provider.TestConnection(context.Background())
	if !result.Connected || !result.NetworkChecked {
		t.Fatalf("Mercado Pago API was not verified: %+v", result)
	}
}
