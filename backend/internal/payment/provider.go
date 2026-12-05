package payment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
)

type Intent struct {
	ID          string
	AmountCents int64
	Description string
	PayerEmail  string
}

type Charge struct {
	Reference string
	QRText    string
	QRBase64  string
}

type Verification struct {
	Reference   string
	Status      string
	AmountCents int64
	ExternalRef string
	Currency    string
}

type Provider interface {
	Name() string
	CreatePIX(context.Context, Intent) (Charge, error)
	Verify(context.Context, string) (Verification, error)
}

type Factory func() (Provider, error)

var (
	providerFactories = map[string]Factory{
		"mercadopago": func() (Provider, error) {
			token := strings.TrimSpace(os.Getenv("MERCADOPAGO_ACCESS_TOKEN"))
			if token == "" {
				return nil, nil
			}
			return NewMercadoPago(token, nil), nil
		},
	}
	providerFactoriesMu sync.RWMutex
)

func Register(name string, factory Factory) error {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || factory == nil {
		return errors.New("payment provider name and factory are required")
	}
	providerFactoriesMu.Lock()
	defer providerFactoriesMu.Unlock()
	if _, exists := providerFactories[name]; exists {
		return fmt.Errorf("payment provider %q is already registered", name)
	}
	providerFactories[name] = factory
	return nil
}

func FromEnv() (Provider, error) {
	name := strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_PROVIDER")))
	if name == "" {
		name = "mercadopago"
	}
	providerFactoriesMu.RLock()
	factory := providerFactories[name]
	providerFactoriesMu.RUnlock()
	if factory == nil {
		return nil, fmt.Errorf("unsupported PAYMENT_PROVIDER %q", name)
	}
	return factory()
}
