package routeros

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("RouterOS REST is not configured")

type Client struct {
	baseURL  string
	username string
	password string
	http     *http.Client
}

type hotspotUser struct {
	ID       string `json:".id"`
	Name     string `json:"name"`
	Disabled string `json:"disabled"`
}

func FromEnv() (*Client, error) {
	rawURL := strings.TrimSpace(os.Getenv("ROUTEROS_URL"))
	username := strings.TrimSpace(os.Getenv("ROUTEROS_USERNAME"))
	password := os.Getenv("ROUTEROS_PASSWORD")
	if rawURL == "" && username == "" && password == "" {
		return nil, nil
	}
	if rawURL == "" || username == "" || password == "" {
		return nil, errors.New("ROUTEROS_URL, ROUTEROS_USERNAME, and ROUTEROS_PASSWORD must all be configured")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("ROUTEROS_URL must be an HTTPS base URL")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: parsed.Hostname()}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	if caPath := strings.TrimSpace(os.Getenv("ROUTEROS_CA_CERT")); caPath != "" {
		caPEM, err := os.ReadFile(caPath)
		if err != nil {
			return nil, fmt.Errorf("read RouterOS CA certificate: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, errors.New("RouterOS CA certificate contains no valid certificates")
		}
		tlsConfig.RootCAs = pool
	}
	return NewClient(rawURL, username, password, &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
	}), nil
}

func NewClient(baseURL, username, password string, client *http.Client) *Client {
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		username: username,
		password: password,
		http:     client,
	}
}

func (c *Client) ChangeAccess(ctx context.Context, hotspotUsername string, allowed bool) error {
	users, err := c.findUser(ctx, hotspotUsername)
	if err != nil {
		return err
	}
	if len(users) == 0 && !allowed {
		return c.disconnectSessions(ctx, hotspotUsername)
	}
	if len(users) != 1 || users[0].ID == "" {
		return fmt.Errorf("HotSpot user %q was not found or is ambiguous", hotspotUsername)
	}
	disabled := "yes"
	if allowed {
		disabled = "no"
	}
	if err := c.request(ctx, http.MethodPatch, "ip/hotspot/user/"+users[0].ID, nil, map[string]string{
		"disabled": disabled,
	}, nil); err != nil {
		return fmt.Errorf("update HotSpot user access: %w", err)
	}
	if allowed {
		return nil
	}
	return c.disconnectSessions(ctx, hotspotUsername)
}

func (c *Client) EnsureUser(ctx context.Context, username, password string) error {
	users, err := c.findUser(ctx, username)
	if err != nil {
		return err
	}
	if len(users) > 1 {
		return fmt.Errorf("HotSpot user %q is ambiguous", username)
	}
	values := map[string]string{"password": password, "disabled": "yes"}
	if profile := strings.TrimSpace(os.Getenv("ROUTEROS_HOTSPOT_PROFILE")); profile != "" {
		values["profile"] = profile
	}
	if len(users) == 1 {
		if users[0].ID == "" {
			return fmt.Errorf("HotSpot user %q has no RouterOS identifier", username)
		}
		if err := c.request(ctx, http.MethodPatch, "ip/hotspot/user/"+users[0].ID, nil, values, nil); err != nil {
			return fmt.Errorf("disable existing HotSpot user: %w", err)
		}
		return nil
	}
	values["name"] = username
	if err := c.request(ctx, http.MethodPost, "ip/hotspot/user", nil, values, nil); err != nil {
		return fmt.Errorf("create disabled HotSpot user: %w", err)
	}
	return nil
}

func (c *Client) RemoveUser(ctx context.Context, hotspotUsername string) error {
	users, err := c.findUser(ctx, hotspotUsername)
	if err != nil {
		return err
	}
	if len(users) > 1 {
		return fmt.Errorf("HotSpot user %q is ambiguous", hotspotUsername)
	}
	if err := c.disconnectSessions(ctx, hotspotUsername); err != nil {
		return err
	}
	if len(users) == 0 {
		return nil
	}
	if err := c.request(ctx, http.MethodDelete, "ip/hotspot/user/"+users[0].ID, nil, nil, nil); err != nil {
		return fmt.Errorf("remove HotSpot user: %w", err)
	}
	return nil
}

func (c *Client) disconnectSessions(ctx context.Context, hotspotUsername string) error {
	active, err := c.activeSessions(ctx, hotspotUsername)
	if err != nil {
		return err
	}
	for _, session := range active {
		if session.ID == "" {
			return errors.New("RouterOS returned an active session without an identifier")
		}
		if err := c.request(ctx, http.MethodDelete, "ip/hotspot/active/"+session.ID, nil, nil, nil); err != nil {
			return fmt.Errorf("disconnect HotSpot session: %w", err)
		}
	}
	return nil
}

func (c *Client) findUser(ctx context.Context, username string) ([]hotspotUser, error) {
	var users []hotspotUser
	err := c.request(ctx, http.MethodGet, "ip/hotspot/user", url.Values{"name": []string{username}}, nil, &users)
	return users, err
}

type activeSession struct {
	ID string `json:".id"`
}

func (c *Client) activeSessions(ctx context.Context, username string) ([]activeSession, error) {
	var sessions []activeSession
	err := c.request(ctx, http.MethodGet, "ip/hotspot/active", url.Values{"user": []string{username}}, nil, &sessions)
	return sessions, err
}

func (c *Client) request(ctx context.Context, method, endpoint string, query url.Values, body any, result any) error {
	target, err := url.Parse(c.baseURL)
	if err != nil {
		return err
	}
	target.Path = path.Join(target.Path, "rest", endpoint)
	if query != nil {
		target.RawQuery = query.Encode()
	}
	var requestBody *bytes.Reader
	if body == nil {
		requestBody = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		requestBody = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), requestBody)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.username, c.password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("RouterOS REST returned HTTP %d", response.StatusCode)
	}
	if result == nil || response.ContentLength == 0 {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		return fmt.Errorf("decode RouterOS REST response: %w", err)
	}
	return nil
}
