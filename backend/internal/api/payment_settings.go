package api

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"ernestonet/backend/internal/payment"
)

const paymentConfigAAD = "ernestonet-payment-config-v1"

type paymentConfigurations map[string]payment.Config

func paymentEncryptionKey() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("PAYMENT_CONFIG_ENCRYPTION_KEY"))
	if raw == "" {
		return nil, errors.New("PAYMENT_CONFIG_ENCRYPTION_KEY is not configured")
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != 32 {
		return nil, errors.New("PAYMENT_CONFIG_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
	}
	return key, nil
}

func encryptPaymentConfig(plaintext []byte, aad string) (string, error) {
	key, err := paymentEncryptionKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, []byte(aad))
	return base64.StdEncoding.EncodeToString(append(nonce, ciphertext...)), nil
}

func decryptPaymentConfig(encoded, aad string) ([]byte, error) {
	key, err := paymentEncryptionKey()
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode encrypted payment settings: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("encrypted payment settings are truncated")
	}
	plaintext, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(aad))
	if err != nil {
		return nil, fmt.Errorf("decrypt payment settings: %w", err)
	}
	return plaintext, nil
}

func (s *Server) loadPaymentConfigurations() (string, paymentConfigurations, bool, error) {
	var activeProvider, encrypted string
	err := s.db.QueryRow(`SELECT active_provider,encrypted_configs FROM payment_settings WHERE id=1`).
		Scan(&activeProvider, &encrypted)
	if err == sql.ErrNoRows {
		configs := paymentConfigurations{}
		if s.payment != nil && s.payment.Name() == "mercadopago" {
			if token := strings.TrimSpace(os.Getenv("MERCADOPAGO_ACCESS_TOKEN")); token != "" {
				configs["mercadopago"] = payment.Config{"accessToken": token}
			}
		}
		return "", configs, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	plaintext, err := decryptPaymentConfig(encrypted, paymentConfigAAD)
	if err != nil {
		return "", nil, true, err
	}
	configs := paymentConfigurations{}
	if err := json.Unmarshal(plaintext, &configs); err != nil {
		return "", nil, true, fmt.Errorf("decode stored payment settings: %w", err)
	}
	return activeProvider, configs, true, nil
}

func (s *Server) configuredPaymentProvider() (payment.Provider, payment.Config, bool, error) {
	activeProvider, configs, hasSettings, err := s.loadPaymentConfigurations()
	if err != nil {
		return nil, nil, false, err
	}
	if activeProvider == "" {
		if s.payment == nil {
			return nil, nil, hasSettings, nil
		}
		if hasSettings {
			return nil, nil, true, nil
		}
		return s.payment, configs[s.payment.Name()], false, nil
	}
	config := configs[activeProvider]
	provider, err := payment.New(activeProvider, config)
	if err != nil {
		return nil, nil, false, err
	}
	return provider, config, true, nil
}

func (s *Server) adminPaymentSettings(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeAdmin(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.getAdminPaymentSettings(w)
	case http.MethodPut:
		s.saveAdminPaymentSettings(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) getAdminPaymentSettings(w http.ResponseWriter) {
	activeProvider, configs, hasSettings, err := s.loadPaymentConfigurations()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível ler a configuração dos meios de pagamento"})
		return
	}
	if activeProvider == "" && !hasSettings && s.payment != nil {
		activeProvider = s.payment.Name()
	}
	type providerStatus struct {
		payment.Definition
		Configured   bool              `json:"configured"`
		Active       bool              `json:"active"`
		Status       string            `json:"status"`
		StoredFields map[string]bool   `json:"storedFields"`
		Values       map[string]string `json:"values"`
		Methods      []methodStatus    `json:"methods"`
	}
	statuses := make([]providerStatus, 0)
	for _, definition := range payment.Catalog() {
		config := configs[definition.ID]
		definition = payment.DefinitionForConfig(definition, config)
		status := providerStatus{
			Definition: definition, Configured: definition.Implemented,
			Active: activeProvider == definition.ID, StoredFields: map[string]bool{},
			Values: map[string]string{}, Methods: []methodStatus{},
		}
		for _, field := range definition.Fields {
			value := strings.TrimSpace(config[field.Key])
			status.StoredFields[field.Key] = value != ""
			if !field.Secret {
				status.Values[field.Key] = value
			}
			if field.Required && value == "" {
				status.Configured = false
			}
		}
		if definition.ID == "infinitepay" && strings.TrimSpace(config["publicURL"]) == "" {
			status.Configured = false
		}
		enabled := map[string]bool{}
		for _, id := range payment.EnabledMethods(definition, config) {
			enabled[id] = true
		}
		for _, method := range definition.Methods {
			status.Methods = append(status.Methods, methodStatus{
				MethodDefinition: method, Enabled: enabled[method.ID],
			})
		}
		hasEnabledMethods := len(payment.EnabledMethods(definition, config)) > 0
		switch {
		case !definition.Implemented:
			status.Status = "unavailable"
		case status.Active && !hasEnabledMethods:
			status.Status = "error"
		case status.Active:
			status.Status = "active"
		case status.Configured && !hasEnabledMethods:
			status.Status = "no_methods"
		case status.Configured && hasEnabledMethods:
			status.Status = "configured"
		default:
			status.Status = "not_configured"
		}
		statuses = append(statuses, status)
	}
	_, keyErr := paymentEncryptionKey()
	transactions, err := s.queryRows(`SELECT id,provider,provider_account_id,method,provider_reference,
		external_transaction_id,amount_cents AS amountCents,status,created_at AS createdAt,confirmed_at AS confirmedAt
		FROM payments ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível ler o histórico de pagamentos"})
		return
	}
	integrationLogs, err := s.queryRows(`SELECT action,details,created_at AS createdAt
		FROM audit_logs WHERE entity_type='payment_provider' ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível ler os logs de integração"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"activeProvider": activeProvider, "mode": "primary", "multiProviderSupported": false,
		"providers": statuses, "encryptionKeyConfigured": keyErr == nil,
		"transactions": transactions, "integrationLogs": integrationLogs,
	})
}

type methodStatus struct {
	payment.MethodDefinition
	Enabled bool `json:"enabled"`
}

func paymentAccountID(providerName string, config payment.Config) string {
	if accountID := strings.TrimSpace(config["accountID"]); accountID != "" {
		return accountID
	}
	return providerName + ":legacy"
}

func (s *Server) testAdminPaymentSettings(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Provider    string            `json:"provider"`
		Credentials map[string]string `json:"credentials"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	definition, ok := paymentDefinition(input.Provider)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Provedor não disponível para teste"})
		return
	}
	_, configs, _, err := s.loadPaymentConfigurations()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível ler as configurações salvas"})
		return
	}
	config := mergePaymentCredentials(configs[input.Provider], input.Credentials, definition)
	if err := validatePaymentConfig(definition, config); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	provider, err := payment.New(input.Provider, config)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	result := provider.TestConnection(ctx)
	cancel()
	s.audit("ADMIN", s.adminActorID(r), "PAYMENT_PROVIDER_TESTED", "payment_provider", input.Provider,
		r.RemoteAddr, map[string]any{
			"provider": input.Provider, "connected": result.Connected, "networkChecked": result.NetworkChecked,
		})
	writeJSON(w, http.StatusOK, map[string]any{"provider": input.Provider, "result": result})
}

func (s *Server) activateAdminPaymentProvider(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Provider string `json:"provider"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	activeProvider, configs, _, err := s.loadPaymentConfigurations()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível ler as configurações salvas"})
		return
	}
	if input.Provider != "" {
		definition, ok := paymentDefinition(input.Provider)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Provedor não implementado ou indisponível"})
			return
		}
		definition = payment.DefinitionForConfig(definition, configs[input.Provider])
		if err := validatePaymentConfig(definition, configs[input.Provider]); err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "Configure o provedor antes de ativá-lo: " + err.Error()})
			return
		}
		if len(payment.EnabledMethods(definition, configs[input.Provider])) == 0 {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "Habilite ao menos um método de pagamento antes de ativar o provedor"})
			return
		}
		if _, err := payment.New(input.Provider, configs[input.Provider]); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	if _, err := paymentEncryptionKey(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Configure PAYMENT_CONFIG_ENCRYPTION_KEY no backend antes de ativar um provedor"})
		return
	}
	encoded, err := json.Marshal(configs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível preparar as configurações"})
		return
	}
	encrypted, err := encryptPaymentConfig(encoded, paymentConfigAAD)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível proteger as configurações"})
		return
	}
	if _, err := s.db.Exec(`INSERT INTO payment_settings(id,active_provider,encrypted_configs,updated_at)
		VALUES(1,?,?,strftime('%Y-%m-%dT%H:%M:%SZ','now'))
		ON CONFLICT(id) DO UPDATE SET active_provider=excluded.active_provider,
		encrypted_configs=excluded.encrypted_configs,updated_at=excluded.updated_at`,
		input.Provider, encrypted); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível alterar o provedor ativo"})
		return
	}
	action := "PAYMENT_PROVIDER_ACTIVATED"
	if input.Provider == "" {
		action = "PAYMENT_PROVIDER_DEACTIVATED"
	}
	s.audit("ADMIN", s.adminActorID(r), action, "payment_provider", input.Provider,
		r.RemoteAddr, map[string]any{"previousProvider": activeProvider, "provider": input.Provider})
	writeJSON(w, http.StatusOK, map[string]any{"activeProvider": input.Provider})
}

func paymentDefinition(id string) (payment.Definition, bool) {
	for _, definition := range payment.Definitions() {
		if definition.ID == id {
			return definition, true
		}
	}
	return payment.Definition{}, false
}

func mergePaymentCredentials(existing payment.Config, credentials map[string]string, definition payment.Definition) payment.Config {
	config := payment.Config{}
	for key, value := range existing {
		config[key] = value
	}
	for _, field := range definition.Fields {
		if value := strings.TrimSpace(credentials[field.Key]); value != "" {
			config[field.Key] = value
		}
	}
	return config
}

func validatePaymentConfig(definition payment.Definition, config payment.Config) error {
	if err := validatePaymentConfigForSave(definition, config); err != nil {
		return err
	}
	if definition.ID == "infinitepay" && strings.TrimSpace(config["publicURL"]) == "" {
		return errors.New("informe a URL pública HTTPS do portal antes de testar ou ativar a InfinitePay")
	}
	return nil
}

func validatePaymentConfigForSave(definition payment.Definition, config payment.Config) error {
	for _, field := range definition.Fields {
		if field.Required && strings.TrimSpace(config[field.Key]) == "" {
			return fmt.Errorf("preencha o campo obrigatório: %s", field.Label)
		}
	}
	return nil
}

func (s *Server) saveAdminPaymentSettings(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Provider    string            `json:"provider"`
		Credentials map[string]string `json:"credentials"`
		Methods     []string          `json:"methods"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	definition, ok := paymentDefinition(input.Provider)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Provedor não implementado ou indisponível"})
		return
	}
	activeProvider, configs, hasSettings, err := s.loadPaymentConfigurations()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível ler a configuração existente"})
		return
	}
	if activeProvider == "" && !hasSettings && s.payment != nil {
		activeProvider = s.payment.Name()
	}
	config := mergePaymentCredentials(configs[input.Provider], input.Credentials, definition)
	if err := validatePaymentConfigForSave(definition, config); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	definition = payment.DefinitionForConfig(definition, config)
	if input.Methods != nil {
		newInfinitePayAPIKey := input.Provider == "infinitepay" &&
			strings.TrimSpace(configs[input.Provider]["apiKey"]) == "" &&
			strings.TrimSpace(config["apiKey"]) != "" && len(input.Methods) == 0
		if newInfinitePayAPIKey {
			delete(config, "enabledMethods")
		} else if err := payment.ConfigureMethods(definition, config, input.Methods); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Método inválido para este provedor"})
			return
		}
	}
	accountID, err := randomID("pcfg")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível gerar o identificador da configuração"})
		return
	}
	config["accountID"] = accountID
	if _, err := payment.New(input.Provider, config); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if _, err := paymentEncryptionKey(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Configure PAYMENT_CONFIG_ENCRYPTION_KEY no ambiente do backend antes de salvar credenciais"})
		return
	}
	configs[input.Provider] = config
	configJSON, err := json.Marshal(configs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível preparar a configuração"})
		return
	}
	encrypted, err := encryptPaymentConfig(configJSON, paymentConfigAAD)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível proteger as credenciais"})
		return
	}
	_, err = s.db.Exec(`INSERT INTO payment_settings(id,active_provider,encrypted_configs,updated_at)
		VALUES(1,?,?,strftime('%Y-%m-%dT%H:%M:%SZ','now'))
		ON CONFLICT(id) DO UPDATE SET active_provider=excluded.active_provider,
		encrypted_configs=excluded.encrypted_configs,updated_at=excluded.updated_at`,
		activeProvider, encrypted)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível salvar as configurações de pagamento"})
		return
	}
	s.audit("ADMIN", s.adminActorID(r), "PAYMENT_PROVIDER_CONFIGURED", "payment_provider", input.Provider,
		r.RemoteAddr, map[string]any{"provider": input.Provider})
	writeJSON(w, http.StatusOK, map[string]any{
		"provider": input.Provider, "configured": validatePaymentConfig(definition, config) == nil,
		"activeProvider": activeProvider,
	})
}

func encodePaymentSnapshot(provider string, config payment.Config, paymentID string) (string, error) {
	if len(config) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	return encryptPaymentConfig(encoded, "payment:"+paymentID+":"+provider)
}

func decodePaymentSnapshot(encoded, provider, paymentID string) (payment.Config, error) {
	plaintext, err := decryptPaymentConfig(encoded, "payment:"+paymentID+":"+provider)
	if err != nil {
		return nil, err
	}
	var config payment.Config
	if err := json.Unmarshal(plaintext, &config); err != nil {
		return nil, fmt.Errorf("decode payment provider snapshot: %w", err)
	}
	return config, nil
}
