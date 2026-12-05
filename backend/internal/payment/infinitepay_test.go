package payment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInfinitePayCreatesHostedCheckoutAndVerifiesPayment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/links":
			if r.Header.Get("X-Api-Key") != "inchk_test-key" {
				t.Errorf("missing InfinitePay API key")
			}
			var body struct {
				Handle   string `json:"handle"`
				OrderNSU string `json:"order_nsu"`
				Redirect string `json:"redirect_url"`
				Webhook  string `json:"webhook_url"`
				Items    []struct {
					Price       int64  `json:"price"`
					Quantity    int    `json:"quantity"`
					Description string `json:"description"`
				} `json:"items"`
				Options map[string]any `json:"options"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Handle != "" || body.OrderNSU != "pay-local" ||
				body.Redirect != "https://portal.example/cliente?payment_id=pay-local" ||
				body.Webhook != "https://portal.example/api/webhooks/infinitepay" ||
				len(body.Items) != 1 || body.Items[0].Price != 2499 || body.Items[0].Quantity != 1 ||
				body.Options["single_payment"] != true {
				t.Errorf("unexpected checkout request: %+v", body)
			}
			methods, ok := body.Options["payment_methods_enabled"].([]any)
			if !ok || len(methods) != 2 || methods[0] != "credit_card" || methods[1] != "pix" {
				t.Errorf("unexpected enabled payment methods: %#v", body.Options["payment_methods_enabled"])
			}
			_, _ = w.Write([]byte(`{"url":"https://checkout.infinitepay.io/link/abc"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/payment_check":
			if r.Header.Get("X-Api-Key") != "inchk_test-key" {
				t.Errorf("missing InfinitePay API key on verification")
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["handle"] != "merchant-tag" || body["order_nsu"] != "pay-local" ||
				body["transaction_nsu"] != "transaction-123" || body["slug"] != "invoice-456" {
				t.Errorf("unexpected payment check request: %+v", body)
			}
			_, _ = w.Write([]byte(`{"success":true,"paid":true,"amount":2499,"paid_amount":2510,"capture_method":"pix"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider := NewInfinitePay("merchant-tag", "https://portal.example", "inchk_test-key", server.Client())
	provider.baseURL = server.URL
	intent := Intent{ID: "pay-local", AmountCents: 2499, Description: "Plano ErnestoNet", PayerName: "Cliente"}
	charge, err := provider.CreateCharge(context.Background(), intent)
	if err != nil {
		t.Fatal(err)
	}
	if charge.Reference != intent.ID || charge.CheckoutURL != "https://checkout.infinitepay.io/link/abc" {
		t.Fatalf("unexpected hosted checkout: %+v", charge)
	}
	verification, err := provider.Verify(context.Background(), charge.Reference, Proof{
		TransactionNSU: "transaction-123", Slug: "invoice-456",
	})
	if err != nil {
		t.Fatal(err)
	}
	if verification.Status != "approved" || verification.AmountCents != intent.AmountCents ||
		verification.ExternalRef != intent.ID || verification.Currency != "BRL" || verification.Method != "pix" {
		t.Fatalf("unexpected verification: %+v", verification)
	}
}

func TestInfinitePayWithoutAPIKeyUsesHandleAndOmitsOptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["handle"] != "merchant-tag" {
			t.Errorf("handle was not sent without an API key: %#v", payload["handle"])
		}
		if _, exists := payload["options"]; exists {
			t.Error("options were sent without an API key")
		}
		_, _ = w.Write([]byte(`{"url":"https://checkout.infinitepay.io/link/abc"}`))
	}))
	defer server.Close()
	provider := NewInfinitePay("merchant-tag", "https://portal.example", "", server.Client())
	provider.baseURL = server.URL
	if _, err := provider.CreateCharge(context.Background(), Intent{
		ID: "pay-local", AmountCents: 2499, Description: "Plano ErnestoNet",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestInfinitePayDisabledPixIsExcludedFromLinkOptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Options struct {
				Methods []string `json:"payment_methods_enabled"`
			} `json:"options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Options.Methods) != 1 || payload.Options.Methods[0] != "credit_card" {
			t.Errorf("disabled PIX was included in checkout options: %+v", payload.Options.Methods)
		}
		_, _ = w.Write([]byte(`{"url":"https://checkout.infinitepay.io/link/abc"}`))
	}))
	defer server.Close()
	provider := NewInfinitePay("merchant-tag", "https://portal.example", "inchk_test-key", server.Client())
	provider.baseURL = server.URL
	provider.enabledMethods = []string{"credit_card"}
	if _, err := provider.CreateCharge(context.Background(), Intent{
		ID: "pay-local", AmountCents: 2499, Description: "Plano ErnestoNet",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestInfinitePayNeverApprovesWithoutVerificationProof(t *testing.T) {
	provider := NewInfinitePay("merchant-tag", "https://portal.example", "", nil)
	if _, err := provider.Verify(context.Background(), "pay-local", Proof{}); err == nil {
		t.Fatal("expected verification to require InfinitePay transaction proof")
	}
}

func TestInfinitePayConnectionTestDoesNotClaimNetworkVerification(t *testing.T) {
	provider := NewInfinitePay("merchant-tag", "https://portal.example", "", nil)
	result := provider.TestConnection(context.Background())
	if result.Connected || result.NetworkChecked || result.Message == "" {
		t.Fatalf("InfinitePay connection test claimed an unverified connection: %+v", result)
	}
}

func TestInfinitePayKeepsUnpaidCheckoutPending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"paid":false,"amount":2499,"paid_amount":0}`))
	}))
	defer server.Close()
	provider := NewInfinitePay("merchant-tag", "https://portal.example", "", server.Client())
	provider.baseURL = server.URL
	verification, err := provider.Verify(context.Background(), "pay-local", Proof{
		TransactionNSU: "transaction-123", Slug: "invoice-456",
	})
	if err != nil {
		t.Fatal(err)
	}
	if verification.Status != "pending" || verification.AmountCents != 2499 {
		t.Fatalf("unpaid checkout was not kept pending: %+v", verification)
	}
}
