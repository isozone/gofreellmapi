package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gofreellmapi/internal/auth"
)

// Auth endpoints aligned with llmfree's /api/auth/* surface.

// GET /api/auth/status (public) — drives the standalone AuthGate.
func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	uid, ok := s.sess.Validate(auth.Bearer(r))
	needsSetup := s.st.UserCount() == 0
	out := map[string]any{
		"needsSetup":       needsSetup,
		"authenticated":    ok,
		"hasLocalPassword": !needsSetup,
		"authSource":       "password",
	}
	if ok {
		out["email"] = s.st.GetUserEmail(uid)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) doLogin(w http.ResponseWriter, email, password string) {
	id, hash, ok, err := s.st.GetUserByEmail(email)
	if err != nil || !ok {
		// Burn comparable CPU on the missing-account path so response timing does
		// not disclose which emails exist (user enumeration).
		auth.BurnPasswordCheck(password)
		writeErr(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}
	if !auth.VerifyPassword(hash, password) {
		writeErr(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}
	tok, exp := s.sess.Create(id)
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expiresAt": exp.Unix()})
}

// POST /api/auth/login {email,password} -> {token}
func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.loginLimit.Allow(ip) {
		sec := s.loginLimit.LockSeconds(ip)
		w.Header().Set("Retry-After", strconv.Itoa(sec))
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}
	var in struct{ Email, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	// doLogin handles the outcome; record it against the limiter by comparing
	// the response: a successful login resets the failure counter.
	ow := newStatusRecorder(w)
	s.doLogin(ow, strings.TrimSpace(in.Email), in.Password)
	if ow.code == http.StatusOK {
		s.loginLimit.RecordSuccess(ip)
	} else {
		s.loginLimit.RecordFailure(ip)
	}
	_ = ow
}

// statusRecorder captures the status code written by a handler so the caller can
// decide how to account for it in the rate limiter.
type statusRecorder struct {
	http.ResponseWriter
	code int
}

func newStatusRecorder(w http.ResponseWriter) *statusRecorder {
	return &statusRecorder{ResponseWriter: w}
}
func (r *statusRecorder) WriteHeader(c int) {
	if r.code == 0 {
		r.code = c
	}
	r.ResponseWriter.WriteHeader(c)
}

// clientIP is the source address used for brute-force throttling. Honors the
// X-Forwarded-For first hop only when the direct peer is loopback (behind a
// trusted reverse proxy); otherwise the direct RemoteAddr is authoritative so a
// client cannot spoof its way past the limiter.
func clientIP(r *http.Request) string {
	if isLoopback(r) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if h := strings.TrimSpace(strings.Split(xff, ",")[0]); h != "" {
				return h
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// POST /api/auth/setup {email,password,setupCode?} -> {token}. First account only;
// remote first-run requires the one-time code printed in the server log.
func (s *Server) authSetup(w http.ResponseWriter, r *http.Request) {
	if s.st.UserCount() > 0 {
		writeErr(w, http.StatusConflict, "setup already complete")
		return
	}
	ip := clientIP(r)
	if !s.loginLimit.Allow(ip) {
		sec := s.loginLimit.LockSeconds(ip)
		w.Header().Set("Retry-After", strconv.Itoa(sec))
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}
	ow := newStatusRecorder(w)
	s.setupCore(ow, r)
	if ow.code == http.StatusOK {
		s.loginLimit.RecordSuccess(ip)
	} else {
		s.loginLimit.RecordFailure(ip)
	}
	return
}

// setupCore is the original first-account logic, extracted so authSetup can
// wrap it with rate-limit accounting.
func (s *Server) setupCore(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		SetupCode string `json:"setupCode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	in.Email = strings.TrimSpace(in.Email)
	if in.Email == "" || len(in.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "valid email and a password of at least 8 characters are required")
		return
	}
	// Remote setup needs the code; loopback is trusted.
	if !isLoopback(r) {
		code, ok := s.st.GetSetting("setup_code")
		if ok && strings.TrimSpace(in.SetupCode) != code {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": map[string]any{"code": "setup_code_required", "message": "one-time setup code required (see server log)"}})
			return
		}
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "hash failed")
		return
	}
	id, err := s.st.AddUser(in.Email, hash)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.st.SetSetting("setup_code", "") // consume
	tok, exp := s.sess.Create(id)
	log.Printf("[auth] first account created: %s", in.Email)
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expiresAt": exp.Unix()})
}

// POST /api/auth/logout (session) — invalidate the bearer session.
func (s *Server) authLogout(w http.ResponseWriter, r *http.Request) {
	s.sess.Invalidate(auth.Bearer(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// POST /api/auth/forgot-password {email} — issue a reset code (logged; no mailer).
func (s *Server) authForgot(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in)
	_, _, ok, _ := s.st.GetUserByEmail(strings.TrimSpace(in.Email))
	if ok {
		b := make([]byte, 5)
		_, _ = rand.Read(b)
		code := strings.ToUpper(hex.EncodeToString(b))
		_ = s.st.SetSetting("reset_code:"+in.Email, code)
		_ = s.st.SetSetting("reset_code_expiry:"+in.Email, strconv.FormatInt(time.Now().Add(30*time.Minute).Unix(), 10))
		log.Printf("[auth] password reset code for %s: %s (valid 30m)", in.Email, code)
	}
	// Do not reveal whether the email exists.
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// POST /api/auth/reset-password {resetCode,newPassword} -> {token}
func (s *Server) authReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ResetCode   string `json:"resetCode"`
		NewPassword string `json:"newPassword"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(in.NewPassword) < 8 {
		writeErr(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	code := strings.TrimSpace(in.ResetCode)
	// find the email whose reset code matches and is unexpired
	rows, _ := s.st.DB.Query(`SELECT key, value FROM settings WHERE key LIKE 'reset_code:%'`)
	var email, saved string
	for rows.Next() {
		var k, v string
		// Constant-time compare: do not let the length of the prefix matched
		// by EqualFold leak how close a guessed code is.
		if rows.Scan(&k, &v) == nil && v != "" && auth.SecureEqual(strings.ToUpper(v), strings.ToUpper(code)) {
			email = strings.TrimPrefix(k, "reset_code:")
			saved = v
		}
	}
	rows.Close()
	if saved == "" {
		writeErr(w, http.StatusBadRequest, "invalid or expired reset code")
		return
	}
	if exp, ok := s.st.GetSetting("reset_code_expiry:" + email); ok {
		var ts int64
		for _, ch := range exp {
			if ch < '0' || ch > '9' {
				ts = 0
				break
			}
			ts = ts*10 + int64(ch-'0')
		}
		if ts < time.Now().Unix() {
			writeErr(w, http.StatusBadRequest, "invalid or expired reset code")
			return
		}
	}
	hash, err := auth.HashPassword(in.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "hash failed")
		return
	}
	if err := s.st.SetPassword(email, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.st.SetSetting("reset_code:"+email, "")
	uid, _, _, _ := s.st.GetUserByEmail(email)
	tok, exp := s.sess.Create(uid)
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expiresAt": exp.Unix(), "email": email})
}
