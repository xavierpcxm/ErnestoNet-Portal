package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"

	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ernestonet/backend/internal/payment"
	"ernestonet/backend/internal/routeros"
	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	db        *sql.DB
	staticDir string
	mux       *http.ServeMux
	router    *routeros.Client
	payment   payment.Provider
}

func New(db *sql.DB, staticDir string) (*Server, error) {
	router, err := routeros.FromEnv()
	if err != nil {
		return nil, err
	}
	paymentProvider, err := payment.FromEnv()
	if err != nil {
		return nil, err
	}
	s := &Server{db: db, staticDir: staticDir, mux: http.NewServeMux(), router: router, payment: paymentProvider}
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
	s.mux.HandleFunc("/api/admin/records", s.adminRecords)
	s.mux.HandleFunc("/api/admin/integrations", s.adminIntegrations)
	s.mux.HandleFunc("/api/admin/customers/", s.adminCustomer)
	s.mux.HandleFunc("/api/admin/plans/", s.adminPlan)
	s.mux.HandleFunc("/api/admin/logout", s.logout)
	s.mux.HandleFunc("/api/payments/create", s.createPayment)
	s.mux.HandleFunc("/api/customer/payments/", s.checkCustomerPayment)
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
	if s.router != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		err := s.router.EnsureUser(ctx, in.Username, in.Password)
		cancel()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "Não foi possível preparar o usuário HotSpot no MikroTik; cadastro não concluído"})
			return
		}
	}
	if err := tx.Commit(); err != nil {
		if s.router != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			_ = s.router.RemoveUser(ctx, in.Username)
			cancel()
		}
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
		PlanID     string
		PlanName   string
		Duration   int
		MaxDevices int
		Status     string
		ExpiresAt  sql.NullString
	}
	err = s.db.QueryRow(`SELECT p.id,p.name,p.duration_days,p.max_devices,s.status,s.expires_at
		FROM subscriptions s JOIN plans p ON p.id=s.plan_id
		WHERE s.customer_id=? ORDER BY s.created_at DESC LIMIT 1`, customerID).
		Scan(&subscription.PlanID, &subscription.PlanName, &subscription.Duration, &subscription.MaxDevices, &subscription.Status, &subscription.ExpiresAt)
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
			"planId": subscription.PlanID, "plan": subscription.PlanName, "durationDays": subscription.Duration,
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
	var totalCustomers, activeCustomers, expiredCustomers, blockedCustomers int
	if err := s.db.QueryRow(`SELECT COUNT(*),
		COALESCE(SUM(status='ACTIVE'),0),COALESCE(SUM(status='EXPIRED'),0),COALESCE(SUM(status='BLOCKED'),0)
		FROM customers`).Scan(&totalCustomers, &activeCustomers, &expiredCustomers, &blockedCustomers); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar clientes"})
		return
	}
	var totalPayments, pendingPayments, confirmedPayments int
	if err := s.db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(status='PENDING'),0),COALESCE(SUM(status='CONFIRMED'),0)
		FROM payments`).Scan(&totalPayments, &pendingPayments, &confirmedPayments); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar pagamentos"})
		return
	}
	var subscriptions, devices int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM subscriptions`).Scan(&subscriptions); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar assinaturas"})
		return
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE active=1 AND removed_at IS NULL`).Scan(&devices); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar dispositivos"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totals": map[string]int{
		"customers": totalCustomers, "activeCustomers": activeCustomers,
		"expiredCustomers": expiredCustomers, "blockedCustomers": blockedCustomers,
		"payments": totalPayments, "pendingPayments": pendingPayments,
		"confirmedPayments": confirmedPayments, "subscriptions": subscriptions,
		"devices": devices,
	}})
}

func (s *Server) adminRecords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.authorizeAdmin(w, r) {
		return
	}
	queries := map[string]string{
		"customers": `SELECT c.id,c.name,c.username,c.phone,c.status,c.starts_at AS startsAt,c.expires_at AS expiresAt,c.created_at AS createdAt,
			(SELECT COUNT(*) FROM devices d WHERE d.customer_id=c.id AND d.removed_at IS NULL) AS deviceCount
			FROM customers c ORDER BY c.created_at DESC LIMIT 500`,
		"plans": `SELECT id,name,price_cents AS priceCents,duration_days AS durationDays,max_devices AS maxDevices,active,created_at AS createdAt
			FROM plans ORDER BY created_at DESC LIMIT 200`,
		"payments": `SELECT p.id,c.name AS customer,p.provider,p.provider_reference AS providerReference,p.amount_cents AS amountCents,p.status,p.created_at AS createdAt,p.confirmed_at AS confirmedAt
			FROM payments p JOIN customers c ON c.id=p.customer_id ORDER BY p.created_at DESC LIMIT 500`,
		"subscriptions": `SELECT s.id,c.name AS customer,p.name AS plan,s.status,s.starts_at AS startsAt,s.expires_at AS expiresAt,s.created_at AS createdAt
			FROM subscriptions s JOIN customers c ON c.id=s.customer_id JOIN plans p ON p.id=s.plan_id ORDER BY s.created_at DESC LIMIT 500`,
		"devices": `SELECT d.id,c.name AS customer,d.name AS device,d.mac_address AS macAddress,d.ip_address AS ipAddress,d.active,d.registered_at AS registeredAt,d.last_seen_at AS lastSeenAt
			FROM devices d JOIN customers c ON c.id=d.customer_id WHERE d.removed_at IS NULL ORDER BY d.registered_at DESC LIMIT 500`,
		"logs": `SELECT id,actor_type AS actorType,actor_id AS actorId,action,entity_type AS entityType,entity_id AS entityId,ip_address AS ipAddress,details,created_at AS createdAt
			FROM audit_logs ORDER BY created_at DESC LIMIT 200`,
	}
	result := make(map[string][]map[string]any, len(queries))
	for key, query := range queries {
		rows, err := s.queryRows(query)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar " + key})
			return
		}
		result[key] = rows
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) queryRows(query string) ([]map[string]any, error) {
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(columns))
		for i, value := range values {
			if bytes, ok := value.([]byte); ok {
				row[columns[i]] = string(bytes)
			} else {
				row[columns[i]] = value
			}
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *Server) adminIntegrations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if !s.authorizeAdmin(w, r) {
		return
	}
	dbStatus := "connected"
	if err := s.db.Ping(); err != nil {
		dbStatus = "error"
	}
	paymentConfig := map[string]bool{
		"mercadoPagoToken": strings.TrimSpace(os.Getenv("MERCADOPAGO_ACCESS_TOKEN")) != "",
	}
	selectedProvider := strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_PROVIDER")))
	if selectedProvider == "" {
		selectedProvider = "mercadopago"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sqlite": map[string]any{
			"implemented": true, "status": dbStatus, "detail": "Banco local ativo; não foi possível avaliar NAND ou persistência do MikroTik neste ambiente.",
		},
		"payments": map[string]any{
			"implemented": true, "configured": s.payment != nil,
			"provider": selectedProvider, "configuration": paymentConfig,
			"availableProviders": map[string]bool{"mercadopago": true, "infinitepay": false},
			"status":             "Mercado Pago PIX cria QR e consulta o pagamento na API oficial; novos provedores implementam a interface Provider. InfinitePay ainda precisa do adaptador próprio.",
		},
		"routeros": map[string]any{
			"implemented": true, "configured": s.router != nil,
			"status": "REST cria usuário HotSpot desabilitado no cadastro e libera/bloqueia o acesso; integração física ainda não foi verificada.",
		},
		"expiration": map[string]any{
			"implemented": true, "automatic": s.router != nil,
			"status": "Com RouterOS configurado, o servidor verifica expirações a cada minuto e bloqueia no MikroTik antes de marcar como expirado.",
		},
		"backup": map[string]any{
			"implemented": false, "automatic": false,
			"status": "Há scripts manuais; backup consistente online, restauração validada e destino USB no MikroTik não foram testados.",
		},
	})
}

func (s *Server) adminCustomer(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeAdmin(w, r) {
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/customers/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" || len(parts) > 2 || (len(parts) == 2 && parts[1] != "block") {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Cliente não encontrado"})
		return
	}
	customerID := parts[0]
	if len(parts) == 2 {
		s.setCustomerBlocked(w, r, customerID)
		return
	}
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if s.router == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Configure a conexão segura com RouterOS antes de remover clientes"})
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao remover cliente"})
		return
	}
	defer tx.Rollback()
	var username string
	if err := tx.QueryRow(`SELECT username FROM customers WHERE id=?`, customerID).Scan(&username); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Cliente não encontrado"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if err := s.router.RemoveUser(ctx, username); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "Não foi possível remover o acesso do cliente no MikroTik; o cadastro foi mantido"})
		return
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE subject_type='CUSTOMER' AND subject_id=?`, customerID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao remover sessões do cliente"})
		return
	}
	result, err := tx.Exec(`DELETE FROM customers WHERE id=?`, customerID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao remover cliente"})
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao confirmar remoção"})
		return
	}
	if affected == 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Cliente não encontrado"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao confirmar remoção"})
		return
	}
	s.audit("ADMIN", s.adminActorID(r), "CUSTOMER_DELETED", "customer", customerID, r.RemoteAddr, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminPlan(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeAdmin(w, r) {
		return
	}
	planID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/plans/"), "/")
	if planID == "" || strings.Contains(planID, "/") {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Plano não encontrado"})
		return
	}
	if r.Method != http.MethodPatch {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		PriceCents *int64 `json:"priceCents"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.PriceCents == nil || *input.PriceCents < 0 || *input.PriceCents > 100_000_000 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Informe priceCents entre 0 e 100000000"})
		return
	}
	result, err := s.db.Exec(`UPDATE plans SET price_cents=?,updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
		*input.PriceCents, planID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao atualizar o preço"})
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao confirmar o preço"})
		return
	}
	if affected == 0 {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Plano não encontrado"})
		return
	}
	s.audit("ADMIN", s.adminActorID(r), "PLAN_PRICE_UPDATED", "plan", planID, r.RemoteAddr,
		map[string]any{"priceCents": *input.PriceCents})
	writeJSON(w, http.StatusOK, map[string]any{"id": planID, "priceCents": *input.PriceCents})
}

func (s *Server) setCustomerBlocked(w http.ResponseWriter, r *http.Request, customerID string) {
	if r.Method != http.MethodPatch {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Blocked *bool `json:"blocked"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Blocked == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Informe blocked como true ou false"})
		return
	}
	if s.router == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Configure a conexão segura com RouterOS para alterar o acesso à internet"})
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao iniciar atualização"})
		return
	}
	defer tx.Rollback()
	var username, previousStatus, newStatus string
	err = tx.QueryRow(`SELECT username,status,CASE
		WHEN expires_at IS NULL THEN 'PENDING'
		WHEN julianday(expires_at)>julianday('now') THEN 'ACTIVE'
		ELSE 'EXPIRED' END FROM customers WHERE id=?`, customerID).
		Scan(&username, &previousStatus, &newStatus)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Cliente não encontrado"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao consultar cliente"})
		return
	}
	action := "CUSTOMER_UNBLOCKED"
	if *in.Blocked {
		action = "CUSTOMER_BLOCKED"
		newStatus = "BLOCKED"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	allowed := newStatus == "ACTIVE"
	if err := s.router.ChangeAccess(ctx, username, allowed); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "RouterOS não confirmou a alteração de acesso; o status do cadastro não foi alterado"})
		return
	}
	if _, err := tx.Exec(`UPDATE customers SET status=?,updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
		newStatus, customerID); err != nil {
		_ = s.router.ChangeAccess(context.Background(), username, previousStatus == "ACTIVE")
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao salvar status; foi tentada a reversão no MikroTik"})
		return
	}
	if err := tx.Commit(); err != nil {
		_ = s.router.ChangeAccess(context.Background(), username, previousStatus == "ACTIVE")
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Erro ao confirmar status; foi tentada a reversão no MikroTik"})
		return
	}
	s.audit("ADMIN", s.adminActorID(r), action, "customer", customerID, r.RemoteAddr, map[string]any{"status": newStatus})
	writeJSON(w, http.StatusOK, map[string]any{"id": customerID, "status": newStatus, "internetAllowed": allowed})
}

func providerName(provider payment.Provider) string {
	if provider == nil {
		return ""
	}
	return provider.Name()
}

func (s *Server) adminActorID(r *http.Request) string {
	cookie, err := r.Cookie("ernestonet_admin")
	if err != nil {
		return ""
	}
	var id string
	_ = s.db.QueryRow(`SELECT subject_id FROM sessions WHERE subject_type='ADMIN' AND token_hash=?`,
		tokenHash(cookie.Value)).Scan(&id)
	return id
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
	if s.payment == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Nenhum provedor de pagamento está configurado"})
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
	var planName string
	if err := s.db.QueryRow(`SELECT price_cents,name FROM plans WHERE id=? AND active=1`, in.PlanID).Scan(&amount, &planName); err != nil {
		writeJSON(w, 400, map[string]any{"error": "Plano inválido"})
		return
	}
	if amount <= 0 {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "O preço do plano precisa ser configurado pelo administrador"})
		return
	}
	var customerEmail string
	if err := s.db.QueryRow(`SELECT COALESCE(email,'') FROM customers WHERE id=?`, customerID).Scan(&customerEmail); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "Conta de cliente não encontrada"})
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
	provider := s.payment.Name()
	if _, err := s.db.Exec(`INSERT INTO payments(id,customer_id,subscription_id,plan_id,provider,provider_reference,amount_cents,status)
		VALUES(?,?,?,?,?,NULL,?, 'PENDING')`, paymentID, customerID, subscriptionID, in.PlanID, provider, amount); err != nil {
		writeJSON(w, 400, map[string]any{"error": "Não foi possível criar cobrança"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	charge, err := s.payment.CreatePIX(ctx, payment.Intent{
		ID: paymentID, AmountCents: amount,
		Description: planName, PayerEmail: customerEmail,
	})
	cancel()
	if err != nil {
		_, _ = s.db.Exec(`UPDATE payments SET status='FAILED',updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`, paymentID)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "O provedor não conseguiu criar o PIX; nenhuma liberação foi feita"})
		return
	}
	if _, err := s.db.Exec(`UPDATE payments SET provider_reference=?,pix_payload=?,qr_code_base64=?,updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=?`,
		charge.Reference, charge.QRText, charge.QRBase64, paymentID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Cobrança criada pelo provedor, mas não foi possível registrar a referência local"})
		return
	}
	s.audit("CUSTOMER", customerID, "PAYMENT_CREATED", "payment", paymentID, r.RemoteAddr, nil)
	writeJSON(w, 201, map[string]any{
		"payment": map[string]any{
			"id": paymentID, "provider": provider, "providerReference": charge.Reference, "amountCents": amount,
			"status": "PENDING", "subscriptionId": subscriptionID,
			"pixCopyPaste": charge.QRText, "qrCodeBase64": charge.QRBase64,
		},
		"integrationImplemented": true,
	})
}

func (s *Server) checkCustomerPayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	customerID, ok := s.customerID(w, r)
	if !ok {
		return
	}
	if s.payment == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Nenhum provedor de pagamento está configurado"})
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/customer/payments/"), "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "check" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Pagamento não encontrado"})
		return
	}
	paymentID := parts[0]
	var providerName, providerReference, status, subscriptionID, planID, customerUsername string
	var amount int64
	err := s.db.QueryRow(`SELECT p.provider,p.provider_reference,p.status,p.subscription_id,p.plan_id,p.amount_cents,c.username
		FROM payments p JOIN customers c ON c.id=p.customer_id WHERE p.id=? AND p.customer_id=?`,
		paymentID, customerID).Scan(&providerName, &providerReference, &status, &subscriptionID, &planID, &amount, &customerUsername)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Pagamento não encontrado"})
		return
	}
	if status == "CONFIRMED" {
		writeJSON(w, http.StatusOK, map[string]any{"status": "CONFIRMED"})
		return
	}
	if providerName != s.payment.Name() || providerReference == "" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Provedor ou referência da cobrança não corresponde à configuração atual"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	verified, err := s.payment.Verify(ctx, providerReference)
	cancel()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "Não foi possível consultar o pagamento diretamente no provedor"})
		return
	}
	if verified.Reference != providerReference || verified.ExternalRef != paymentID ||
		verified.AmountCents != amount || verified.Currency != "BRL" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Os dados confirmados pelo provedor não correspondem à cobrança"})
		return
	}
	if verified.Status != "approved" {
		switch verified.Status {
		case "rejected", "cancelled", "refunded", "charged_back":
			_, _ = s.db.Exec(`UPDATE payments SET status='FAILED',updated_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=? AND status='PENDING'`, paymentID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": strings.ToUpper(verified.Status)})
		return
	}
	if s.router == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Pagamento aprovado, mas o RouterOS não está configurado para liberar o acesso"})
		return
	}
	var customerStatus string
	if err := s.db.QueryRow(`SELECT status FROM customers WHERE id=?`, customerID).Scan(&customerStatus); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível consultar o cliente"})
		return
	}
	if customerStatus == "BLOCKED" {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Cliente bloqueado pelo administrador; acesso não liberado"})
		return
	}
	ctx, cancel = context.WithTimeout(r.Context(), 8*time.Second)
	err = s.router.ChangeAccess(ctx, customerUsername, true)
	cancel()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "Pagamento aprovado, mas o MikroTik não confirmou a liberação"})
		return
	}
	rollbackRouterAccess := true
	defer func() {
		if rollbackRouterAccess {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			_ = s.router.ChangeAccess(ctx, customerUsername, false)
		}
	}()
	tx, err := s.db.Begin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "Não foi possível registrar a ativação; o acesso foi bloqueado novamente"})
		return
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	var duration int
	if err := tx.QueryRow(`SELECT duration_days FROM plans WHERE id=?`, planID).Scan(&duration); err != nil {
		writeJSON(w, 400, map[string]any{"error": "Plano inválido"})
		return
	}
	expires := now.Add(time.Duration(duration) * 24 * time.Hour).Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE payments SET status='CONFIRMED',confirmed_at=?,updated_at=? WHERE id=?`,
		now.Format(time.RFC3339), now.Format(time.RFC3339), paymentID); err != nil {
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
	rollbackRouterAccess = false
	s.audit("SYSTEM", "", "PAYMENT_CONFIRMED", "payment", paymentID, r.RemoteAddr, nil)
	writeJSON(w, 200, map[string]any{"status": "CONFIRMED", "expiresAt": expires, "internetAllowed": true})
}

func (s *Server) expireSubscriptions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.authorizeAdmin(w, r) {
		return
	}
	n, err := s.expireSubscriptionsNow(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "Não foi possível expirar e bloquear as assinaturas no MikroTik"})
		return
	}
	s.audit("SYSTEM", "", "SUBSCRIPTIONS_EXPIRED", "subscription", "", r.RemoteAddr, map[string]any{"affected": n})
	writeJSON(w, 200, map[string]any{"expired": n})
}

func (s *Server) expireSubscriptionsNow(ctx context.Context) (int64, error) {
	if s.router == nil {
		return 0, routeros.ErrNotConfigured
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := s.db.Query(`SELECT s.id,s.customer_id,c.username,
		EXISTS(SELECT 1 FROM subscriptions live WHERE live.customer_id=s.customer_id AND live.status='ACTIVE' AND live.expires_at>?)
		FROM subscriptions s JOIN customers c ON c.id=s.customer_id
		WHERE s.status='ACTIVE' AND s.expires_at<=?`, now, now)
	if err != nil {
		return 0, err
	}
	type expiredSubscription struct {
		id, customerID, username string
		hasActive                bool
	}
	var expired []expiredSubscription
	for rows.Next() {
		var item expiredSubscription
		if err := rows.Scan(&item.id, &item.customerID, &item.username, &item.hasActive); err != nil {
			rows.Close()
			return 0, err
		}
		expired = append(expired, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	var count int64
	for _, item := range expired {
		if !item.hasActive {
			callCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			err := s.router.ChangeAccess(callCtx, item.username, false)
			cancel()
			if err != nil {
				return count, fmt.Errorf("block expired customer %q: %w", item.username, err)
			}
		}
		tx, err := s.db.Begin()
		if err != nil {
			return count, err
		}
		_, err = tx.Exec(`UPDATE subscriptions SET status='EXPIRED',updated_at=? WHERE id=? AND status='ACTIVE' AND expires_at<=?`, now, item.id, now)
		if err == nil {
			_, err = tx.Exec(`UPDATE customers SET status=CASE WHEN EXISTS(
				SELECT 1 FROM subscriptions WHERE customer_id=? AND status='ACTIVE' AND expires_at>?
			) THEN 'ACTIVE' ELSE 'EXPIRED' END,updated_at=? WHERE id=?`, item.customerID, now, now, item.customerID)
		}
		if err != nil {
			_ = tx.Rollback()
			return count, err
		}
		if err := tx.Commit(); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func (s *Server) StartExpirationWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		log.Printf("subscription expiration worker disabled: invalid interval %s", interval)
		return
	}
	if s.router == nil {
		log.Printf("subscription expiration worker disabled: %v", routeros.ErrNotConfigured)
		return
	}
	go func() {
		run := func() {
			workCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			if count, err := s.expireSubscriptionsNow(workCtx); err != nil {
				log.Printf("subscription expiration failed: %v", err)
			} else if count > 0 {
				log.Printf("expired %d subscription(s)", count)
			}
		}
		run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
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
