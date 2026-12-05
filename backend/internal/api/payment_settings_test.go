package api

import (
	"strings"
	"testing"

	"ernestonet/backend/internal/payment"
)

func TestPaymentCredentialsAreEncryptedAndBoundToProviderContext(t *testing.T) {
	t.Setenv("PAYMENT_CONFIG_ENCRYPTION_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	secret := []byte(`{"accessToken":"mp-live-secret-token"}`)
	encrypted, err := encryptPaymentConfig(secret, "payment:pay-1:mercadopago")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encrypted, "mp-live-secret-token") {
		t.Fatal("encrypted payment credential contains the original secret")
	}
	decrypted, err := decryptPaymentConfig(encrypted, "payment:pay-1:mercadopago")
	if err != nil {
		t.Fatal(err)
	}
	if string(decrypted) != string(secret) {
		t.Fatalf("decrypted credential mismatch: %s", decrypted)
	}
	if _, err := decryptPaymentConfig(encrypted, "payment:pay-2:mercadopago"); err == nil {
		t.Fatal("encrypted snapshot was accepted for a different payment context")
	}
}

func TestEnvironmentProviderConfigIsAvailableForPaymentSnapshots(t *testing.T) {
	s, _ := testServer(t)
	t.Setenv("MERCADOPAGO_ACCESS_TOKEN", "mp-env-secret")
	var err error
	s.payment, err = payment.New("mercadopago", payment.Config{"accessToken": "mp-env-secret"})
	if err != nil {
		t.Fatal(err)
	}
	provider, config, configured, err := s.configuredPaymentProvider()
	if err != nil || provider == nil || provider.Name() != "mercadopago" || configured {
		t.Fatalf("environment provider not loaded: provider=%v configured=%v err=%v", provider, configured, err)
	}
	if config["accessToken"] != "mp-env-secret" {
		t.Fatal("environment credentials were not returned for the payment snapshot")
	}
	snapshot, err := encodePaymentSnapshot(provider.Name(), config, "payment-1")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodePaymentSnapshot(snapshot, provider.Name(), "payment-1")
	if err != nil {
		t.Fatal(err)
	}
	if decoded["accessToken"] != "mp-env-secret" {
		t.Fatal("environment credentials did not survive snapshot encryption")
	}
	if _, err := payment.New(provider.Name(), decoded); err != nil {
		t.Fatalf("snapshot credentials could not recreate provider: %v", err)
	}
}
