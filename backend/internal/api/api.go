package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	db        *sql.DB
	staticDir string
	mux       *http.ServeMux
}

func New(db *sql.DB, staticDir string) (*Server, error) {
	s := &Server{db: db, staticDir: staticDir, mux: http.NewServeMux()}
	if err := s.bootstrapAdmin(); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/health", s.health)
	s.mux.HandleFunc("/api/plans", s.plans)
	s.mux.HandleFunc("/api/auth/register", s.register)
	s.mux.HandleFunc("/api/auth/login", s.customerLogin)
	s.mux.HandleFunc("/api/auth/me", s.adminMe)
	s.mux.HandleFunc("/api/auth/logout", s.logout)
	s.mux.HandleFunc("/api/customer/login", s.customerLogin)
	s.mux.HandleFunc("/api/customer/logout", s.logout)
	s.mux.HandleFunc("/api/customer/me", s.customerProfile)
	s.mux.HandleFunc("/api/admin/login", s.adminLogin)
	s.mux.HandleFunc("/api/admin/dashboard", s.adminDashboard)
	s.mux.HandleFunc("/api/admin/logout", s.logout)
	s.mux.HandleFunc("/api/payments/create", s.createPayment)
	s.mux.HandleFunc("/api/payments/confirm", s.confirmPayment)
	s.mux.HandleFunc("/api/subscriptions/expire", s.expireSubscriptions)

	if _, err := os.Stat(s.staticDir); err == nil {
		s.mux.Handle("/", http.HandlerFunc(s.serveStatic))
	}
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	requested := filepath.Join(s.staticDir, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/")))
	if info, err := os.Stat(requested); err == nil && !info.IsDir() {
		http.ServeFile(w, r, requested)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.staticDir, "index.html"))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 100<<10)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON inválido"})
		return false
	}
	return true
}

func randomID(prefix string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(b), nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func setCookie(w http.ResponseWriter, name, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: os.Getenv("COOKIE_SECURE") == "true",
		MaxAge: maxAge,
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var ok int
	if err := s.db.QueryRow("SELECT 1").Scan(&ok); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "database": "sqlite"})
}

func (s *Server) plans(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	rows, err := s.db.Query("SELECT id,name,price_cents,duration_days,max_devices FROM plans WHERE active=1")
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao consultar planos"})
		return
	}
	defer rows.Close()
	type plan struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		PriceCents   int64  `json:"priceCents"`
		DurationDays int    `json:"durationDays"`
		MaxDevices   int    `json:"maxDevices"`
	}
	out := []plan{}
	for rows.Next() {
		var p plan
		if err := rows.Scan(&p.ID, &p.Name, &p.PriceCents, &p.DurationDays, &p.MaxDevices); err == nil {
			out = append(out, p)
		}
	}
	writeJSON(w, 200, map[string]any{"plans": out})
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Name, Username, Phone, Email, Password string
		PlanID                                 string
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Username) < 3 || len(in.Username) > 64 || len(in.Password) < 8 {
		writeJSON(w, 400, map[string]any{"error": "Informe nome, usuário válido e senha com pelo menos 8 caracteres"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao proteger senha"})
		return
	}
	customerID, _ := randomID("cus")
	if in.PlanID == "" {
		in.PlanID = "ernestonet-30d"
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao iniciar cadastro"})
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO customers(id,name,phone,email,username,password_hash,status) VALUES(?,?,?,?,?,?, 'PENDING')`,
		customerID, in.Name, in.Phone, in.Email, in.Username, string(hash)); err != nil {
		writeJSON(w, 409, map[string]any{"error": "Usuário já cadastrado"})
		return
	}
	subID, _ := randomID("sub")
	if _, err := tx.Exec(`INSERT INTO subscriptions(id,customer_id,plan_id,status) VALUES(?,?,?, 'PENDING')`, subID, customerID, in.PlanID); err != nil {
		writeJSON(w, 400, map[string]any{"error": "Plano inválido"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao salvar cadastro"})
		return
	}
	rawToken, err := s.createSession("CUSTOMER", customerID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Cadastro salvo, mas não foi possível iniciar a sessão"})
		return
	}
	setCookie(w, "ernestonet_customer", rawToken, 7*24*60*60)
	s.audit("CUSTOMER", customerID, "CUSTOMER_REGISTERED", "customer", customerID, r.RemoteAddr, nil)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":           map[string]any{"id": customerID, "name": in.Name, "username": in.Username, "role": "CUSTOMER"},
		"subscriptionId": subID,
	})
}

func (s *Server) customerLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in struct{ Username, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	var id, hash string
	err := s.db.QueryRow(`SELECT id,password_hash FROM customers WHERE username=?`, strings.ToLower(strings.TrimSpace(in.Username))).Scan(&id, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		writeJSON(w, 401, map[string]any{"error": "Usuário ou senha inválidos"})
		return
	}
	s.issueSession(w, r, "CUSTOMER", id)
}

func (s *Server) customerMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	customerID, ok := s.customerID(w, r)
	if !ok {
		return
	}
	var id, name, username string
	if err := s.db.QueryRow(`SELECT id,name,username FROM customers WHERE id=?`, customerID).
		Scan(&id, &name, &username); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Sessão inválida"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": map[string]any{"id": id, "name": name, "username": username, "role": "CUSTOMER"}})
}

func (s *Server) adminMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	cookie, err := r.Cookie("ernestonet_admin")
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Não autenticado"})
		return
	}
	var id, username, role string
	err = s.db.QueryRow(`SELECT a.id,a.username,a.role FROM sessions s JOIN admin_users a ON a.id=s.subject_id
		WHERE s.subject_type='ADMIN' AND s.token_hash=? AND julianday(s.expires_at)>julianday('now') AND a.active=1`,
		tokenHash(cookie.Value)).Scan(&id, &username, &role)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Sessão inválida"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": map[string]any{"id": id, "username": username, "role": role}})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	for _, name := range []string{"ernestonet_admin", "ernestonet_customer"} {
		if cookie, err := r.Cookie(name); err == nil {
			_, _ = s.db.Exec(`DELETE FROM sessions WHERE token_hash=?`, tokenHash(cookie.Value))
		}
		http.SetCookie(w, &http.Cookie{
			Name: name, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
			Secure: os.Getenv("COOKIE_SECURE") == "true", MaxAge: -1,
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) customerID(w http.ResponseWriter, r *http.Request) (string, bool) {
	cookie, err := r.Cookie("ernestonet_customer")
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Entre na sua conta de cliente"})
		return "", false
	}
	var id string
	err = s.db.QueryRow(`SELECT c.id FROM sessions s JOIN customers c ON c.id=s.subject_id
		WHERE s.subject_type='CUSTOMER' AND s.token_hash=? AND julianday(s.expires_at)>julianday('now')`,
		tokenHash(cookie.Value)).Scan(&id)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Sessão de cliente inválida"})
		return "", false
	}
	return id, true
}

func nullableString(value sql.NullString) any {
	if !value.Valid {
		return nil
	}
	return value.String
}

func (s *Server) customerProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	customerID, ok := s.customerID(w, r)
	if !ok {
		return
	}
	var profile struct {
		ID, Name, Username, Status string
		StartsAt, ExpiresAt        sql.NullString
	}
	err := s.db.QueryRow(`SELECT id,name,username,status,starts_at,expires_at FROM customers WHERE id=?`, customerID).
		Scan(&profile.ID, &profile.Name, &profile.Username, &profile.Status, &profile.StartsAt, &profile.ExpiresAt)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar conta"})
		return
	}
	var subscription struct {
		PlanName   string
		Duration   int
		MaxDevices int
		Status     string
		ExpiresAt  sql.NullString
	}
	err = s.db.QueryRow(`SELECT p.name,p.duration_days,p.max_devices,s.status,s.expires_at
		FROM subscriptions s JOIN plans p ON p.id=s.plan_id
		WHERE s.customer_id=? ORDER BY s.created_at DESC LIMIT 1`, customerID).
		Scan(&subscription.PlanName, &subscription.Duration, &subscription.MaxDevices, &subscription.Status, &subscription.ExpiresAt)
	if err != nil && err != sql.ErrNoRows {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar assinatura"})
		return
	}
	payments, err := s.db.Query(`SELECT id,amount_cents,status,created_at,confirmed_at FROM payments
		WHERE customer_id=? ORDER BY created_at DESC LIMIT 10`, customerID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar pagamentos"})
		return
	}
	defer payments.Close()
	paymentRows := []map[string]any{}
	for payments.Next() {
		var id, status, createdAt string
		var amount int64
		var confirmedAt sql.NullString
		if err := payments.Scan(&id, &amount, &status, &createdAt, &confirmedAt); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao ler pagamentos"})
			return
		}
		paymentRows = append(paymentRows, map[string]any{
			"id": id, "amountCents": amount, "status": status, "createdAt": createdAt,
			"confirmedAt": nullableString(confirmedAt),
		})
	}
	if err := payments.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao ler pagamentos"})
		return
	}
	devices, err := s.db.Query(`SELECT id,name,mac_address,active,registered_at,last_seen_at FROM devices
		WHERE customer_id=? AND removed_at IS NULL ORDER BY registered_at DESC`, customerID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar dispositivos"})
		return
	}
	defer devices.Close()
	deviceRows := []map[string]any{}
	for devices.Next() {
		var id string
		var name, mac, lastSeen sql.NullString
		var active int
		var registeredAt string
		if err := devices.Scan(&id, &name, &mac, &active, &registeredAt, &lastSeen); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao ler dispositivos"})
			return
		}
		deviceRows = append(deviceRows, map[string]any{
			"id": id, "name": nullableString(name), "macAddress": nullableString(mac),
			"active": active == 1, "registeredAt": registeredAt, "lastSeenAt": nullableString(lastSeen),
		})
	}
	if err := devices.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao ler dispositivos"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"customer": map[string]any{
			"id": profile.ID, "name": profile.Name, "username": profile.Username,
			"status": profile.Status, "startsAt": nullableString(profile.StartsAt),
			"expiresAt": nullableString(profile.ExpiresAt),
		},
		"subscription": map[string]any{
			"plan": subscription.PlanName, "durationDays": subscription.Duration,
			"maxDevices": subscription.MaxDevices, "status": subscription.Status,
			"expiresAt": nullableString(subscription.ExpiresAt),
		},
		"payments": paymentRows, "devices": deviceRows,
	})
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in struct{ Username, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	var id, hash, role string
	var active int
	err := s.db.QueryRow(`SELECT id,password_hash,role,active FROM admin_users WHERE username=?`, strings.ToLower(strings.TrimSpace(in.Username))).Scan(&id, &hash, &role, &active)
	if err != nil || active != 1 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		writeJSON(w, 401, map[string]any{"error": "Usuário ou senha inválidos"})
		return
	}
	s.issueAdminSession(w, r, id, strings.ToLower(strings.TrimSpace(in.Username)), role)
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, subjectType, subjectID string) {
	raw, err := s.createSession(subjectType, subjectID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível iniciar sessão"})
		return
	}
	cookieName := "ernestonet_admin"
	if subjectType == "CUSTOMER" {
		cookieName = "ernestonet_customer"
	}
	setCookie(w, cookieName, raw, 7*24*60*60)
	if subjectType == "CUSTOMER" {
		var username string
		_ = s.db.QueryRow(`SELECT username FROM customers WHERE id=?`, subjectID).Scan(&username)
		writeJSON(w, 200, map[string]any{
			"ok":   true,
			"user": map[string]any{"id": subjectID, "username": username, "role": "CUSTOMER"},
		})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) createSession(subjectType, subjectID string) (string, error) {
	raw, err := randomID("ses")
	if err != nil {
		return "", err
	}
	sessionID, err := randomID("sid")
	if err != nil {
		return "", err
	}
	expires := time.Now().UTC().Add(7 * 24 * time.Hour).Format(time.RFC3339)
	_, err = s.db.Exec(`INSERT INTO sessions(id,subject_type,subject_id,token_hash,expires_at) VALUES(?,?,?,?,?)`,
		sessionID, subjectType, subjectID, tokenHash(raw), expires)
	return raw, err
}

func (s *Server) issueAdminSession(w http.ResponseWriter, r *http.Request, adminID, username, role string) {
	raw, err := s.createSession("ADMIN", adminID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível iniciar sessão"})
		return
	}
	setCookie(w, "ernestonet_admin", raw, 7*24*60*60)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"user": map[string]any{"id": adminID, "username": username, "role": role},
	})
}

func (s *Server) adminDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.authorizeAdmin(w, r) {
		return
	}
	var customers, active, pending, confirmed int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM customers`).Scan(&customers)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM customers WHERE status='ACTIVE'`).Scan(&active)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM payments WHERE status='PENDING'`).Scan(&pending)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM payments WHERE status='CONFIRMED'`).Scan(&confirmed)
	writeJSON(w, 200, map[string]any{"totals": map[string]int{
		"customers": customers, "activeCustomers": active,
		"pendingPayments": pending, "confirmedPayments": confirmed,
	}})
}

func (s *Server) authorizeAdmin(w http.ResponseWriter, r *http.Request) bool {
	cookie, err := r.Cookie("ernestonet_admin")
	if err != nil {
		writeJSON(w, 401, map[string]any{"error": "Não autenticado"})
		return false
	}
	var active int
	err = s.db.QueryRow(`SELECT a.active FROM sessions s JOIN admin_users a ON a.id=s.subject_id
		WHERE s.subject_type='ADMIN' AND s.token_hash=? AND julianday(s.expires_at)>julianday('now')`, tokenHash(cookie.Value)).Scan(&active)
	if err != nil || active != 1 {
		writeJSON(w, 401, map[string]any{"error": "Sessão inválida"})
		return false
	}
	return true
}

func (s *Server) bootstrapAdmin() error {
	username := strings.ToLower(strings.TrimSpace(os.Getenv("MASTER_USERNAME")))
	password := os.Getenv("MASTER_BOOTSTRAP_PASSWORD")
	if username == "" {
		username = "bombeirogm"
	}
	if password == "" {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRow(`SELECT id FROM admin_users WHERE role='MASTER' LIMIT 1`).Scan(&id)
	if err == sql.ErrNoRows {
		id, _ = randomID("adm")
		_, err = tx.Exec(`INSERT INTO admin_users(id,username,password_hash,role,protected,active)
			VALUES(?,?,?,?,1,1)`, id, username, string(hash), "MASTER")
	} else if err == nil {
		_, err = tx.Exec(`UPDATE admin_users
			SET username=?,password_hash=?,protected=1,active=1,updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now')
			WHERE id=?`, username, string(hash), id)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Server) createPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	customerID, ok := s.customerID(w, r)
	if !ok {
		return
	}
	var in struct {
		PlanID string `json:"planId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.PlanID == "" {
		in.PlanID = "ernestonet-30d"
	}
	var amount int64
	if err := s.db.QueryRow(`SELECT price_cents FROM plans WHERE id=? AND active=1`, in.PlanID).Scan(&amount); err != nil {
		writeJSON(w, 400, map[string]any{"error": "Plano inválido"})
		return
	}
	var subscriptionID string
	err := s.db.QueryRow(`SELECT id FROM subscriptions WHERE customer_id=? AND plan_id=? AND status='PENDING'
		ORDER BY created_at DESC LIMIT 1`, customerID, in.PlanID).Scan(&subscriptionID)
	if err == sql.ErrNoRows {
		subscriptionID, err = randomID("sub")
		if err == nil {
			_, err = s.db.Exec(`INSERT INTO subscriptions(id,customer_id,plan_id,status) VALUES(?,?,?,'PENDING')`,
				subscriptionID, customerID, in.PlanID)
		}
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível preparar a assinatura"})
		return
	}
	paymentID, err := randomID("pay")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível criar cobrança"})
		return
	}
	provider := os.Getenv("INFINITEPAY_PROVIDER")
	if provider == "" {
		provider = "infinitepay"
	}
	reference, err := randomID("charge")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível criar referência de cobrança"})
		return
	}
	if _, err := s.db.Exec(`INSERT INTO payments(id,customer_id,subscription_id,plan_id,provider,provider_reference,amount_cents,status)
		VALUES(?,?,?,?,?,?,?, 'PENDING')`, paymentID, customerID, subscriptionID, in.PlanID, provider, reference, amount); err != nil {
		writeJSON(w, 400, map[string]any{"error": "Não foi possível criar cobrança"})
		return
	}
	s.audit("CUSTOMER", customerID, "PAYMENT_CREATED", "payment", paymentID, r.RemoteAddr, nil)
	writeJSON(w, 201, map[string]any{
		"payment": map[string]any{
			"id": paymentID, "providerReference": reference, "amountCents": amount,
			"status": "PENDING", "subscriptionId": subscriptionID,
		},
		"configured": os.Getenv("INFINITEPAY_CREATE_URL") != "" && os.Getenv("INFINITEPAY_TOKEN") != "",
	})
}

func (s *Server) confirmPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	secret := os.Getenv("INFINITEPAY_WEBHOOK_SECRET")
	provided := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if secret == "" || len(secret) != len(provided) || subtle.ConstantTimeCompare([]byte(secret), []byte(provided)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Webhook de pagamento não autorizado"})
		return
	}
	var in struct {
		PaymentID, ProviderReference, TXID string
	}
	if !readJSON(w, r, &in) {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro interno"})
		return
	}
	defer tx.Rollback()
	var status, subscriptionID, customerID, planID string
	err = tx.QueryRow(`SELECT status,subscription_id,customer_id,plan_id FROM payments WHERE id=?`, in.PaymentID).
		Scan(&status, &subscriptionID, &customerID, &planID)
	if err != nil {
		writeJSON(w, 404, map[string]any{"error": "Pagamento não encontrado"})
		return
	}
	if status == "CONFIRMED" {
		tx.Rollback()
		writeJSON(w, 200, map[string]any{"ok": true, "idempotent": true})
		return
	}
	now := time.Now().UTC()
	var duration int
	if err := tx.QueryRow(`SELECT duration_days FROM plans WHERE id=?`, planID).Scan(&duration); err != nil {
		writeJSON(w, 400, map[string]any{"error": "Plano inválido"})
		return
	}
	expires := now.Add(time.Duration(duration) * 24 * time.Hour).Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE payments SET status='CONFIRMED',txid=?,provider_reference=COALESCE(NULLIF(?,''),provider_reference),confirmed_at=?,updated_at=? WHERE id=?`,
		in.TXID, in.ProviderReference, now.Format(time.RFC3339), now.Format(time.RFC3339), in.PaymentID); err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao confirmar pagamento"})
		return
	}
	if _, err := tx.Exec(`UPDATE subscriptions SET status='ACTIVE',starts_at=?,expires_at=?,updated_at=? WHERE id=?`,
		now.Format(time.RFC3339), expires, now.Format(time.RFC3339), subscriptionID); err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao ativar assinatura"})
		return
	}
	if _, err := tx.Exec(`UPDATE customers SET status='ACTIVE',starts_at=COALESCE(starts_at,?),expires_at=?,updated_at=? WHERE id=?`,
		now.Format(time.RFC3339), expires, now.Format(time.RFC3339), customerID); err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao ativar cliente"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao confirmar ativação"})
		return
	}
	s.audit("SYSTEM", "", "PAYMENT_CONFIRMED", "payment", in.PaymentID, r.RemoteAddr, nil)
	writeJSON(w, 200, map[string]any{"ok": true, "expiresAt": expires})
}

func (s *Server) expireSubscriptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.authorizeAdmin(w, r) {
		return
	}
	result, err := s.db.Exec(`UPDATE subscriptions SET status='EXPIRED',updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now')
		WHERE status='ACTIVE' AND expires_at<=strftime('%Y-%m-%dT%H:%M:%SZ','now')`)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": "Erro ao expirar assinaturas"})
		return
	}
	_, _ = s.db.Exec(`UPDATE customers SET status='EXPIRED',updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now')
		WHERE status='ACTIVE' AND expires_at<=strftime('%Y-%m-%dT%H:%M:%SZ','now')`)
	n, _ := result.RowsAffected()
	s.audit("SYSTEM", "", "SUBSCRIPTIONS_EXPIRED", "subscription", "", r.RemoteAddr, map[string]any{"affected": n})
	writeJSON(w, 200, map[string]any{"expired": n})
}

func (s *Server) audit(actorType, actorID, action, entityType, entityID, ip string, details any) {
	id, _ := randomID("log")
	detailsJSON := ""
	if details != nil {
		if b, err := json.Marshal(details); err == nil {
			detailsJSON = string(b)
		}
	}
	_, _ = s.db.Exec(`INSERT INTO audit_logs(id,actor_type,actor_id,action,entity_type,entity_id,ip_address,details)
		VALUES(?,?,?,?,?,?,?,?)`, id, actorType, actorID, action, entityType, entityID, ip, detailsJSON)
}

func envInt(name string, fallback int) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
