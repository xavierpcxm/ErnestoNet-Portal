package payment

import (
	"context"
	"testing"
)

func TestProviderCatalogDoesNotMarkUnimplementedGatewaysAsAvailable(t *testing.T) {
	status := make(map[string]bool)
	for _, definition := range Catalog() {
		status[definition.ID] = definition.Implemented
	}
	for _, id := range []string{"mercadopago", "infinitepay"} {
		if !status[id] {
			t.Fatalf("implemented provider %q is missing from the catalog", id)
		}
	}
	for _, id := range []string{"efi", "pagbank", "asaas"} {
		if status[id] {
			t.Fatalf("provider %q was presented as implemented without an adapter", id)
		}
	}
}

func TestPaymentMethodsCanBeDisabledAndUnsupportedMethodsAreRejected(t *testing.T) {
	var definition Definition
	for _, candidate := range Definitions() {
		if candidate.ID == "mercadopago" {
			definition = candidate
			break
		}
	}
	if definition.ID == "" {
		t.Fatal("Mercado Pago definition is missing")
	}
	config := Config{}
	if got := EnabledMethods(definition, config); len(got) != 1 || got[0] != "pix" {
		t.Fatalf("default methods=%v, want PIX", got)
	}
	if err := ConfigureMethods(definition, config, nil); err != nil {
		t.Fatal(err)
	}
	if got := EnabledMethods(definition, config); len(got) != 0 {
		t.Fatalf("disabled payment method is still enabled: %v", got)
	}
	if err := ConfigureMethods(definition, config, []string{"credit_card"}); err == nil {
		t.Fatal("unsupported Mercado Pago method was accepted")
	}
}

func TestInfinitePayConfigExposesHostedCheckoutAndAlwaysKeepsCardEnabled(t *testing.T) {
	var definition Definition
	for _, candidate := range Definitions() {
		if candidate.ID == "infinitepay" {
			definition = candidate
			break
		}
	}
	if definition.ID == "" {
		t.Fatal("InfinitePay definition is missing")
	}
	config := Config{"apiKey": "inchk_configured"}
	definition = DefinitionForConfig(definition, config)
	if len(definition.Methods) != 2 || definition.Methods[0].ID != "credit_card" || definition.Methods[1].ID != "pix" {
		t.Fatalf("unexpected API-key payment methods: %+v", definition.Methods)
	}
	if err := ConfigureMethods(definition, config, nil); err != nil {
		t.Fatal(err)
	}
	if got := EnabledMethods(definition, config); len(got) != 1 || got[0] != "credit_card" {
		t.Fatalf("disabling PIX must leave card enabled, got %v", got)
	}
	checkout := EnabledCheckoutMethods(definition, config)
	if len(checkout) != 1 || checkout[0].ID != "hosted_checkout" {
		t.Fatalf("unexpected customer checkout methods: %+v", checkout)
	}
}

func TestInfinitePayCanBeSavedWithoutPublicURLButCannotCreateCharge(t *testing.T) {
	provider, err := New("infinitepay", Config{"handle": "merchant-tag"})
	if err != nil {
		t.Fatalf("partial InfinitePay config should be saveable: %v", err)
	}
	if err := provider.CheckCredentials(context.Background()); err == nil {
		t.Fatal("InfinitePay config without a public URL passed readiness validation")
	}
	if _, err := provider.CreateCharge(context.Background(), Intent{ID: "pay-local", AmountCents: 100}); err == nil {
		t.Fatal("InfinitePay created a charge without a public URL")
	}
}
