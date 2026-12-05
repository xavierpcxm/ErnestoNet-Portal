package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const infinitePayAPI = "https://api.checkout.infinitepay.io"

type InfinitePay struct {
	handle         string
	publicURL      string
	apiKey         string
	enabledMethods []string
	baseURL        string
	client         *http.Client
}

func NewInfinitePay(handle, publicURL, apiKey string, client *http.Client) *InfinitePay {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &InfinitePay{
		handle: strings.TrimSpace(handle), publicURL: strings.TrimRight(strings.TrimSpace(publicURL), "/"),
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: infinitePayAPI, client: client,
	}
}

func (p *InfinitePay) Name() string { return "infinitepay" }

func (p *InfinitePay) CreateCharge(ctx context.Context, intent Intent) (Charge, error) {
	if intent.AmountCents < 100 {
		return Charge{}, fmt.Errorf("InfinitePay checkout requires a payment of at least R$ 1,00")
	}
	if err := p.CheckCredentials(ctx); err != nil {
		return Charge{}, err
	}
	method := strings.TrimSpace(intent.Method)
	if method == "" {
		method = "hosted_checkout"
	}
	if method != "hosted_checkout" {
		return Charge{}, fmt.Errorf("InfinitePay method %q is not supported by this integration", method)
	}
	redirectURL := p.publicURL + "/cliente?payment_id=" + url.QueryEscape(intent.ID)
	payload := map[string]any{
		"order_nsu":    intent.ID,
		"redirect_url": redirectURL,
		"webhook_url":  p.publicURL + "/api/webhooks/infinitepay",
		"items": []map[string]any{{
			"quantity": 1, "price": intent.AmountCents, "description": intent.Description,
		}},
	}
	if p.apiKey == "" {
		payload["handle"] = p.handle
	}
	if p.apiKey != "" {
		methods := []string{"credit_card", "pix"}
		if p.enabledMethods != nil {
			methods = append([]string(nil), p.enabledMethods...)
		}
		paymentMethods := []string{"credit_card"}
		for _, enabledMethod := range methods {
			if enabledMethod == "pix" {
				paymentMethods = append(paymentMethods, "pix")
				break
			}
		}
		payload["options"] = map[string]any{
			"single_payment": true, "payment_methods_enabled": paymentMethods,
		}
	}
	if intent.PayerName != "" || intent.PayerEmail != "" || intent.PayerPhone != "" {
		customer := map[string]string{}
		if intent.PayerName != "" {
			customer["name"] = intent.PayerName
		}
		if intent.PayerEmail != "" {
			customer["email"] = intent.PayerEmail
		}
		if phone := phoneE164(intent.PayerPhone); phone != "" {
			customer["phone_number"] = phone
		}
		payload["customer"] = customer
	}
	var response struct {
		URL         string `json:"url"`
		CheckoutURL string `json:"checkout_url"`
		Link        string `json:"link"`
	}
	if err := p.request(ctx, http.MethodPost, "/links", payload, &response); err != nil {
		return Charge{}, err
	}
	checkoutURL := strings.TrimSpace(response.URL)
	if checkoutURL == "" {
		checkoutURL = strings.TrimSpace(response.CheckoutURL)
	}
	if checkoutURL == "" {
		checkoutURL = strings.TrimSpace(response.Link)
	}
	parsed, err := url.Parse(checkoutURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" ||
		(parsed.Hostname() != "infinitepay.io" && !strings.HasSuffix(parsed.Hostname(), ".infinitepay.io")) {
		return Charge{}, fmt.Errorf("InfinitePay response did not contain a valid HTTPS checkout URL")
	}
	return Charge{Reference: intent.ID, CheckoutURL: checkoutURL, Method: method}, nil
}

func (p *InfinitePay) Verify(ctx context.Context, orderNSU string, proof Proof) (Verification, error) {
	if strings.TrimSpace(proof.TransactionNSU) == "" || strings.TrimSpace(proof.Slug) == "" {
		return Verification{}, fmt.Errorf("InfinitePay payment return is missing transaction_nsu or slug")
	}
	var response struct {
		Success       bool        `json:"success"`
		Paid          bool        `json:"paid"`
		Amount        json.Number `json:"amount"`
		PaidAmount    json.Number `json:"paid_amount"`
		CaptureMethod string      `json:"capture_method"`
	}
	if err := p.request(ctx, http.MethodPost, "/payment_check", map[string]string{
		"handle": p.handle, "order_nsu": orderNSU,
		"transaction_nsu": proof.TransactionNSU, "slug": proof.Slug,
	}, &response); err != nil {
		return Verification{}, err
	}
	status := "pending"
	if response.Success && response.Paid {
		status = "approved"
		if response.CaptureMethod != "credit_card" && response.CaptureMethod != "pix" {
			return Verification{}, fmt.Errorf("InfinitePay response is missing a supported capture_method")
		}
	}
	amount, err := paymentAmountCents(response.Amount)
	if err != nil {
		return Verification{}, fmt.Errorf("InfinitePay response is missing the original payment amount: %w", err)
	}
	return Verification{
		Reference: orderNSU, Status: status, AmountCents: amount,
		ExternalRef: orderNSU, ExternalTransactionID: proof.TransactionNSU,
		Method: response.CaptureMethod, Currency: "BRL",
	}, nil
}

func (p *InfinitePay) CheckCredentials(context.Context) error {
	if p.handle == "" {
		return fmt.Errorf("InfinitePay handle is required")
	}
	parsed, err := url.Parse(p.publicURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("InfinitePay requires a credential-free HTTPS public portal URL without query or fragment")
	}
	return nil
}

func (p *InfinitePay) TestConnection(ctx context.Context) ConnectionTest {
	if err := p.CheckCredentials(ctx); err != nil {
		return ConnectionTest{Connected: false, NetworkChecked: false, Message: err.Error()}
	}
	return ConnectionTest{
		NetworkChecked: false,
		Message:        "Configuração local válida. Não há sandbox: o teste oficial da InfinitePay cria um link real, então este painel não fez uma chamada externa. Valide com uma cobrança controlada.",
	}
}

func (p *InfinitePay) request(ctx context.Context, method, endpoint string, payload any, output any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+endpoint, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("X-Api-Key", p.apiKey)
	}
	response, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("request InfinitePay: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("InfinitePay returned HTTP %d", response.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	decoder.UseNumber()
	if err := decoder.Decode(output); err != nil {
		return fmt.Errorf("decode InfinitePay response: %w", err)
	}
	return nil
}

func paymentAmountCents(amount json.Number) (int64, error) {
	if value, err := amount.Int64(); err == nil {
		return value, nil
	}
	value, err := strconv.ParseFloat(amount.String(), 64)
	if err != nil {
		return 0, err
	}
	return int64(value + 0.5), nil
}

func phoneE164(phone string) string {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return ""
	}
	digits := strings.Builder{}
	for _, character := range phone {
		if character >= '0' && character <= '9' {
			digits.WriteRune(character)
		} else if character != '+' && character != ' ' && character != '-' && character != '(' && character != ')' {
			return ""
		}
	}
	value := digits.String()
	if strings.HasPrefix(phone, "+") && len(value) >= 10 && len(value) <= 15 {
		return "+" + value
	}
	if len(value) == 10 || len(value) == 11 {
		return "+55" + value
	}
	return ""
}
