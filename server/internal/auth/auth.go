package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"golang.org/x/crypto/bcrypt"
	"io"
	"magnet-player/server/internal/config"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const Cookie = "mp_session"

type Sessions interface {
	PutSession(string, time.Time) error
	SessionValid(string) bool
	DeleteSession(string) error
	PruneSessions() error
}
type attempt struct {
	count int
	since time.Time
}
type Auth struct {
	cfg      config.AuthConfig
	sessions Sessions
	mu       sync.Mutex
	attempts map[string]attempt
}

// New constructs cookie authentication with a bounded login attempt registry.
func New(c config.AuthConfig, s Sessions) *Auth {
	return &Auth{cfg: c, sessions: s, attempts: map[string]attempt{}}
}
func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func response(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, status int, code, message string) {
	response(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func (a *Auth) allowed(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.attempts {
		if now.Sub(v.since) > time.Minute {
			delete(a.attempts, k)
		}
	}
	v := a.attempts[ip]
	if v.since.IsZero() {
		v.since = now
	}
	v.count++
	if len(a.attempts) >= 4096 && v.count == 1 {
		return false
	}
	a.attempts[ip] = v
	return v.count <= 10
}

// Login verifies bcrypt credentials and creates a hashed, expiring session.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.Enabled {
		response(w, 200, map[string]bool{"authenticated": true})
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !a.allowed(ip) {
		w.Header().Set("Retry-After", "60")
		failure(w, 429, "rate_limited", "尝试次数过多，请稍后再试")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil || dec.Decode(&struct{}{}) != io.EOF || body.Username == "" || len(body.Username) > 64 || body.Password == "" || len(body.Password) > 72 {
		failure(w, 400, "bad_request", "请输入有效账号和密码")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(a.cfg.AdminPasswordHash), []byte(body.Password)) != nil || body.Username != a.cfg.AdminUsername {
		failure(w, 401, "invalid_credentials", "账号或密码不正确")
		return
	}
	token := make([]byte, 32)
	if _, e := rand.Read(token); e != nil {
		failure(w, 500, "internal_error", "无法创建登录会话")
		return
	}
	raw := hex.EncodeToString(token)
	expiry := time.Now().Add(a.cfg.SessionTTL)
	if e := a.sessions.PruneSessions(); e != nil {
		failure(w, 500, "internal_error", "无法维护登录会话")
		return
	}
	if e := a.sessions.PutSession(hash(raw), expiry); e != nil {
		failure(w, 500, "internal_error", "无法保存登录会话")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: Cookie, Value: raw, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: a.cfg.SecureCookie || r.TLS != nil, Expires: expiry, MaxAge: int(a.cfg.SessionTTL.Seconds())})
	response(w, 200, map[string]bool{"authenticated": true})
}

// Logout invalidates the durable token before clearing its cookie.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie(Cookie); e == nil {
		if e = a.sessions.DeleteSession(hash(c.Value)); e != nil {
			failure(w, 500, "internal_error", "退出失败，请重试")
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: Cookie, Value: "", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: a.cfg.SecureCookie || r.TLS != nil, MaxAge: -1})
	w.WriteHeader(204)
}

// Me reports the current authenticated mode.
func (a *Auth) Me(w http.ResponseWriter, r *http.Request) {
	response(w, 200, map[string]bool{"authenticated": true, "authEnabled": a.cfg.Enabled})
}

// Require authenticates API and media requests; SSE connections are rechecked periodically.
func (a *Auth) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.cfg.Enabled {
			next.ServeHTTP(w, r)
			return
		}
		c, e := r.Cookie(Cookie)
		if e != nil || len(c.Value) != 64 || !a.sessions.SessionValid(hash(c.Value)) {
			failure(w, 401, "unauthorized", "请先登录")
			return
		}
		if r.URL.Path != "/api/events" {
			next.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go a.watchSession(ctx, cancel, hash(c.Value))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (a *Auth) watchSession(ctx context.Context, cancel context.CancelFunc, token string) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !a.sessions.SessionValid(token) {
				cancel()
				return
			}
		}
	}
}

// JSONOnly enforces same-origin JSON mutations, including login and logout.
func JSONOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" || r.Method == "HEAD" || r.Method == "OPTIONS" {
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			failure(w, 403, "csrf_rejected", "请求来源无效")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			scheme := "http"
			if r.TLS != nil {
				scheme = "https"
			}
			if origin != scheme+"://"+r.Host && origin != "https://"+r.Host {
				failure(w, 403, "csrf_rejected", "请求来源无效")
				return
			}
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/library/upload" && r.Header.Get("Content-Type") == "application/octet-stream" {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			failure(w, 415, "unsupported_media_type", "请使用 application/json")
			return
		}
		next.ServeHTTP(w, r)
	})
}
