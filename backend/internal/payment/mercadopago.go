package payment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const mercadoPagoAPI = "https://api.mercadopago.com"

type MercadoPago struct {
	token   string
	baseURL string
	client  *http.Client
}

func NewMercadoPago(token string, client *http.Client) *MercadoPago {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &MercadoPago{token: token, baseURL: mercadoPagoAPI, client: client}
}

func (m *MercadoPago) Name() string { return "mercadopago" }

func (m *MercadoPago) CreateCharge(ctx context.Context, intent Intent) (Charge, error) {
	if intent.AmountCents <= 0 {
		return Charge{}, fmt.Errorf("payment amount must be positive")
	}
	method := strings.TrimSpace(intent.Method)
	if method == "" {
		method = "pix"
	}
	if method != "pix" {
		return Charge{}, fmt.Errorf("Mercado Pago method %q is not supported by this integration", method)
	}
	if strings.TrimSpace(intent.PayerEmail) == "" {
		return Charge{}, fmt.Errorf("customer email is required by Mercado Pago PIX")
	}
	idempotencyKey := uuidKey(intent.ID)
	payload := map[string]any{
		"transaction_amount": float64(intent.AmountCents) / 100,
		"description":        intent.Description,
		"payment_method_id":  "pix",
		"external_reference": intent.ID,
		"payer": map[string]string{
			"email": intent.PayerEmail,
		},
	}
	var response struct {
		ID                 json.Number `json:"id"`
		Status             string      `json:"status"`
		ExternalReference  string      `json:"external_reference"`
		TransactionDetails struct {
			QRCode       string `json:"qr_code"`
			QRCodeBase64 string `json:"qr_code_base64"`
		} `json:"transaction_details"`
	}
	if err := m.request(ctx, http.MethodPost, "/v1/payments", payload, idempotencyKey, &response); err != nil {
		return Charge{}, err
	}
	if response.ID.String() == "" || response.ExternalReference != intent.ID || response.TransactionDetails.QRCode == "" {
		return Charge{}, fmt.Errorf("Mercado Pago response is missing a payment reference or PIX QR code")
	}
	return Charge{
		Reference: response.ID.String(), QRText: response.TransactionDetails.QRCode,
		QRBase64: response.TransactionDetails.QRCodeBase64, Method: method,
	}, nil
}

func (m *MercadoPago) Verify(ctx context.Context, reference string, _ Proof) (Verification, error) {
	var response struct {
		ID                json.Number `json:"id"`
		Status            string      `json:"status"`
		ExternalReference string      `json:"external_reference"`
		TransactionAmount float64     `json:"transaction_amount"`
		CurrencyID        string      `json:"currency_id"`
		PaymentMethodID   string      `json:"payment_method_id"`
	}
	if err := m.request(ctx, http.MethodGet, "/v1/payments/"+url.PathEscape(reference), nil, "", &response); err != nil {
		return Verification{}, err
	}
	cents := int64(math.Round(response.TransactionAmount * 100))
	return Verification{
		Reference: response.ID.String(), Status: response.Status, AmountCents: cents,
		ExternalRef: response.ExternalReference, ExternalTransactionID: response.ID.String(),
		Method: response.PaymentMethodID, Currency: response.CurrencyID,
	}, nil
}

func (m *MercadoPago) CheckCredentials(ctx context.Context) error {
	var response map[string]any
	return m.request(ctx, http.MethodGet, "/users/me", nil, "", &response)
}

func (m *MercadoPago) TestConnection(ctx context.Context) ConnectionTest {
	if err := m.CheckCredentials(ctx); err != nil {
		var networkError *url.Error
		if errors.As(err, &networkError) {
			return ConnectionTest{NetworkChecked: true, Message: "Erro de comunicação com o Mercado Pago: " + networkError.Err.Error()}
		}
		return ConnectionTest{NetworkChecked: true, Message: "O Mercado Pago rejeitou ou não conseguiu validar as credenciais: " + err.Error()}
	}
	return ConnectionTest{Connected: true, NetworkChecked: true, Message: "Conexão validada com a API do Mercado Pago."}
}

func (m *MercadoPago) request(ctx context.Context, method, endpoint string, payload any, idempotencyKey string, output any) error {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.baseURL+endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Idempotency-Key", idempotencyKey)
	}
	response, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("request Mercado Pago: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("Mercado Pago returned HTTP %d", response.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	decoder.UseNumber()
	if err := decoder.Decode(output); err != nil {
		return fmt.Errorf("decode Mercado Pago response: %w", err)
	}
	return nil
}

func uuidKey(value string) string {
	sum := sha256.Sum256([]byte(value))
	var rawBytes [16]byte
	copy(rawBytes[:], sum[:])
	rawBytes[6] = (rawBytes[6] & 0x0f) | 0x50
	rawBytes[8] = (rawBytes[8] & 0x3f) | 0x80
	raw := hex.EncodeToString(rawBytes[:])
	return raw[:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:]
}
