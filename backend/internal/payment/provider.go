package payment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

type Intent struct {
	ID          string
	AmountCents int64
	Description string
	PayerEmail  string
	PayerName   string
	PayerPhone  string
	Method      string
}

type Charge struct {
	Reference   string
	QRText      string
	QRBase64    string
	CheckoutURL string
	Method      string
}

type Proof struct {
	TransactionNSU string
	Slug           string
}

type Verification struct {
	Reference             string
	Status                string
	AmountCents           int64
	ExternalRef           string
	ExternalTransactionID string
	Method                string
	Currency              string
}

type Provider interface {
	Name() string
	CreateCharge(context.Context, Intent) (Charge, error)
	Verify(context.Context, string, Proof) (Verification, error)
	CheckCredentials(context.Context) error
	TestConnection(context.Context) ConnectionTest
}

type ConnectionTest struct {
	Connected      bool   `json:"connected"`
	NetworkChecked bool   `json:"networkChecked"`
	Message        string `json:"message"`
}

type Field struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Secret   bool   `json:"secret"`
	Required bool   `json:"required"`
	Type     string `json:"type"`
}

type MethodDefinition struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Selectable     bool   `json:"selectable"`
	DefaultEnabled bool   `json:"defaultEnabled"`
}

type Definition struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Description     string             `json:"description"`
	Implemented     bool               `json:"implemented"`
	Fields          []Field            `json:"fields"`
	Methods         []MethodDefinition `json:"methods"`
	CheckoutMethods []MethodDefinition `json:"checkoutMethods"`
	CheckoutModes   []string           `json:"checkoutModes"`
}

type Config map[string]string
type Factory func(Config) (Provider, error)

type registration struct {
	definition Definition
	factory    Factory
}

var (
	providers   = map[string]registration{}
	providersMu sync.RWMutex
)

func init() {
	mustRegister(Definition{
		ID: "mercadopago", Name: "Mercado Pago",
		Description:     "PIX com QR Code e confirmação direta pela API do Mercado Pago.",
		Implemented:     true,
		Fields:          []Field{{Key: "accessToken", Label: "Access Token", Secret: true, Required: true, Type: "password"}},
		Methods:         []MethodDefinition{{ID: "pix", Name: "PIX", Selectable: true, DefaultEnabled: true}},
		CheckoutMethods: []MethodDefinition{{ID: "pix", Name: "PIX", Selectable: true, DefaultEnabled: true}},
		CheckoutModes:   []string{"PIX com QR Code integrado"},
	}, func(config Config) (Provider, error) {
		token := strings.TrimSpace(config["accessToken"])
		if token == "" {
			return nil, errors.New("informe o access token do Mercado Pago")
		}
		return NewMercadoPago(token, nil), nil
	})
	mustRegister(Definition{
		ID: "infinitepay", Name: "InfinitePay",
		Description: "Checkout hospedado. Com API key, o PIX pode ser habilitado ou desabilitado; cartão permanece ativo.",
		Implemented: true,
		Fields: []Field{
			{Key: "handle", Label: "InfiniteTag (sem $; necessária para consultar pagamentos)", Required: true, Type: "text"},
			{Key: "publicURL", Label: "URL pública do portal (HTTPS; opcional ao salvar, necessária para ativar)", Type: "url"},
			{Key: "apiKey", Label: "API key (opcional; necessária para opções do checkout)", Secret: true, Type: "password"},
		},
		Methods:         []MethodDefinition{{ID: "account_methods", Name: "Métodos padrão da conta InfinitePay", DefaultEnabled: true}},
		CheckoutMethods: []MethodDefinition{{ID: "hosted_checkout", Name: "Checkout hospedado", DefaultEnabled: true}},
		CheckoutModes:   []string{"Checkout hospedado"},
	}, func(config Config) (Provider, error) {
		handle := strings.TrimPrefix(strings.TrimSpace(config["handle"]), "$")
		publicURL := strings.TrimRight(strings.TrimSpace(config["publicURL"]), "/")
		if handle == "" {
			return nil, errors.New("informe a InfiniteTag")
		}
		if len(handle) > 64 {
			return nil, errors.New("a InfiniteTag deve ter no máximo 64 caracteres")
		}
		apiKey := strings.TrimSpace(config["apiKey"])
		if apiKey != "" && (!strings.HasPrefix(apiKey, "inchk_") || len(apiKey) > 200) {
			return nil, errors.New("a API key InfinitePay deve começar com inchk_ e ter no máximo 200 caracteres")
		}
		for _, character := range handle {
			if !(character >= 'a' && character <= 'z') &&
				!(character >= 'A' && character <= 'Z') &&
				!(character >= '0' && character <= '9') &&
				character != '-' && character != '_' && character != '.' {
				return nil, errors.New("a InfiniteTag contém caracteres inválidos")
			}
		}
		provider := NewInfinitePay(handle, publicURL, apiKey, nil)
		if apiKey != "" {
			provider.enabledMethods = EnabledMethods(DefinitionForConfig(Definition{
				ID: "infinitepay", Methods: infinitePayMethodDefinitions(),
			}, config), config)
		}
		if publicURL != "" {
			if err := provider.CheckCredentials(context.Background()); err != nil {
				return nil, err
			}
		}
		return provider, nil
	})
}

func mustRegister(definition Definition, factory Factory) {
	if err := Register(definition, factory); err != nil {
		panic(err)
	}
}

func Register(definition Definition, factory Factory) error {
	definition.ID = strings.ToLower(strings.TrimSpace(definition.ID))
	if definition.ID == "" || strings.TrimSpace(definition.Name) == "" || factory == nil {
		return errors.New("payment provider definition and factory are required")
	}
	providersMu.Lock()
	defer providersMu.Unlock()
	if _, exists := providers[definition.ID]; exists {
		return fmt.Errorf("payment provider %q is already registered", definition.ID)
	}
	providers[definition.ID] = registration{definition: definition, factory: factory}
	return nil
}

func Definitions() []Definition {
	providersMu.RLock()
	defer providersMu.RUnlock()
	definitions := make([]Definition, 0, len(providers))
	for _, provider := range providers {
		definitions = append(definitions, provider.definition)
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].ID < definitions[j].ID })
	return definitions
}

func Catalog() []Definition {
	definitions := Definitions()
	definitions = append(definitions,
		Definition{ID: "efi", Name: "Efí Bank", Description: "Integração ainda não implementada.", Implemented: false},
		Definition{ID: "pagbank", Name: "PagBank", Description: "Integração ainda não implementada.", Implemented: false},
		Definition{ID: "asaas", Name: "Asaas", Description: "Integração ainda não implementada.", Implemented: false},
	)
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].ID < definitions[j].ID })
	return definitions
}

func DefinitionForConfig(definition Definition, config Config) Definition {
	if definition.ID == "infinitepay" && strings.TrimSpace(config["apiKey"]) != "" {
		definition.Methods = infinitePayMethodDefinitions()
	}
	return definition
}

func infinitePayMethodDefinitions() []MethodDefinition {
	return []MethodDefinition{
		{ID: "credit_card", Name: "Cartão de crédito (sempre habilitado)", DefaultEnabled: true},
		{ID: "pix", Name: "PIX", Selectable: true, DefaultEnabled: true},
	}
}

func EnabledMethods(definition Definition, config Config) []string {
	enabled := map[string]bool{}
	_, explicitlyConfigured := config["enabledMethods"]
	if raw, exists := config["enabledMethods"]; exists {
		for _, id := range strings.Split(raw, ",") {
			enabled[strings.TrimSpace(id)] = true
		}
	}
	result := make([]string, 0, len(definition.Methods))
	for _, method := range definition.Methods {
		if (!method.Selectable && method.DefaultEnabled) ||
			(method.Selectable && ((method.DefaultEnabled && !explicitlyConfigured) || enabled[method.ID])) {
			result = append(result, method.ID)
		}
	}
	return result
}

func EnabledCheckoutMethods(definition Definition, config Config) []MethodDefinition {
	enabled := map[string]bool{}
	for _, id := range EnabledMethods(definition, config) {
		enabled[id] = true
	}
	if definition.ID == "infinitepay" {
		if len(enabled) > 0 {
			return definition.CheckoutMethods
		}
		return nil
	}
	methods := make([]MethodDefinition, 0, len(definition.CheckoutMethods))
	for _, method := range definition.CheckoutMethods {
		if enabled[method.ID] {
			methods = append(methods, method)
		}
	}
	return methods
}

func ConfigureMethods(definition Definition, config Config, requested []string) error {
	selectable := map[string]bool{}
	for _, method := range definition.Methods {
		if method.Selectable {
			selectable[method.ID] = true
		}
	}
	enabled := map[string]bool{}
	for _, id := range requested {
		id = strings.TrimSpace(id)
		if !selectable[id] {
			return fmt.Errorf("payment method %q is not configurable for provider %q", id, definition.ID)
		}
		enabled[id] = true
	}
	selected := make([]string, 0, len(enabled))
	for _, method := range definition.Methods {
		if method.Selectable && enabled[method.ID] {
			selected = append(selected, method.ID)
		}
	}
	config["enabledMethods"] = strings.Join(selected, ",")
	return nil
}

func New(name string, config Config) (Provider, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	providersMu.RLock()
	entry, exists := providers[name]
	providersMu.RUnlock()
	if !exists {
		return nil, fmt.Errorf("unsupported PAYMENT_PROVIDER %q", name)
	}
	return entry.factory(config)
}

func FromEnv() (Provider, error) {
	name := strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_PROVIDER")))
	if name == "" {
		name = "mercadopago"
	}
	if name == "infinitepay" {
		return nil, nil
	}
	if name != "mercadopago" {
		return nil, fmt.Errorf("provider %q must be configured from the administrator payment settings", name)
	}
	token := strings.TrimSpace(os.Getenv("MERCADOPAGO_ACCESS_TOKEN"))
	if token == "" {
		return nil, nil
	}
	return New(name, Config{"accessToken": token})
}
