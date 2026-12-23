package httpapi

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"oak-webadmin/internal/config"
	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/postgres"
	"oak-webadmin/internal/service"

	"github.com/coreos/go-oidc/v3/oidc"
)

const sessionCookie = "oak_session"

//go:embed dist
var webFiles embed.FS

type Server struct {
	mu           sync.RWMutex
	cfg          config.Config
	control      *service.Control
	setupToken   string
	loginLimit   *rateLimiter
	connectLimit *rateLimiter
	oidcMu       sync.Mutex
	oidcProvider *oidc.Provider
	oidcIssuer   string
}

func New(cfg config.Config, setupToken string) *Server {
	return &Server{
		cfg: cfg, setupToken: setupToken, loginLimit: newRateLimiter(8, 5*time.Minute),
		connectLimit: newRateLimiter(10, 5*time.Minute),
	}
}

func (s *Server) SetControl(control *service.Control) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.control = control
}

func (s *Server) Control() (*service.Control, config.Config, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.control, s.cfg, s.control != nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/setup/status", s.setupStatus)
	mux.HandleFunc("POST /api/v1/setup", s.setup)
	mux.HandleFunc("GET /api/v1/session", s.session)
	mux.HandleFunc("POST /api/v1/session/login", s.login)
	mux.HandleFunc("POST /api/v1/session/header", s.headerLogin)
	mux.HandleFunc("GET /api/v1/auth/methods", s.authMethods)
	mux.HandleFunc("GET /api/v1/auth/oidc/start", s.oidcStart)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.oidcCallback)
	mux.HandleFunc("POST /api/v1/session/logout", s.logout)
	mux.HandleFunc("GET /api/v1/me/databases", s.authenticated(s.myDatabases, false))
	mux.HandleFunc("GET /api/v1/me/database-credentials", s.authenticated(s.myDatabaseCredentials, false))
	mux.HandleFunc("POST /api/v1/me/database-credentials/regenerate", s.authenticated(s.regenerateDatabaseCredentials, false))
	mux.HandleFunc("PUT /api/v1/me/password", s.authenticated(s.changePassword, false))
	mux.HandleFunc("POST /api/v2/connect", s.connect)
	mux.HandleFunc("GET /api/v1/admin/users", s.authenticated(s.listUsers, true))
	mux.HandleFunc("POST /api/v1/admin/users", s.authenticated(s.createUser, true))
	mux.HandleFunc("PATCH /api/v1/admin/users/{username}", s.authenticated(s.updateUser, true))
	mux.HandleFunc("DELETE /api/v1/admin/users/{username}", s.authenticated(s.deleteUser, true))
	mux.HandleFunc("POST /api/v1/admin/users/{username}/password", s.authenticated(s.resetUserPassword, true))
	mux.HandleFunc("GET /api/v1/admin/groups", s.authenticated(s.listGroups, true))
	mux.HandleFunc("POST /api/v1/admin/groups", s.authenticated(s.createGroup, true))
	mux.HandleFunc("DELETE /api/v1/admin/groups/{name}", s.authenticated(s.deleteGroup, true))
	mux.HandleFunc("GET /api/v1/admin/databases", s.authenticated(s.listDatabases, true))
	mux.HandleFunc("POST /api/v1/admin/databases", s.authenticated(s.createDatabase, true))
	mux.HandleFunc("POST /api/v1/admin/databases/{name}/migrate", s.authenticated(s.migrateDatabase, true))
	mux.HandleFunc("POST /api/v1/admin/sync", s.authenticated(s.syncAccess, true))
	mux.HandleFunc("GET /api/v1/admin/databases/{name}/grants", s.authenticated(s.getGrants, true))
	mux.HandleFunc("PUT /api/v1/admin/databases/{name}/grants", s.authenticated(s.putGrants, true))
	mux.HandleFunc("GET /", s.spa)
	return s.securityHeaders(mux)
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) spa(w http.ResponseWriter, r *http.Request) {
	files, _ := fs.Sub(webFiles, "dist")
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path != "" && path != "index.html" {
		if file, err := files.Open(path); err == nil {
			file.Close()
			http.FileServer(http.FS(files)).ServeHTTP(w, r)
			return
		}
	}
	data, err := fs.ReadFile(files, "index.html")
	if err != nil {
		http.Error(w, "前端资源未构建", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: secure,
		SameSite: http.SameSiteStrictMode, Expires: expires, MaxAge: int(time.Until(expires).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

func (s *Server) sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (s *Server) createSession(ctx context.Context, w http.ResponseWriter, username *string) (meta.Session, error) {
	control, cfg, ok := s.Control()
	if !ok {
		return meta.Session{}, errors.New("控制面尚未配置")
	}
	token, session, err := control.Store.CreateSession(ctx, username)
	if err == nil {
		s.setSessionCookie(w, token, session.Expires, cfg.SecureCookies)
	}
	return session, err
}

func (s *Server) validSession(r *http.Request) (meta.Session, *service.Control, config.Config, error) {
	control, cfg, ok := s.Control()
	if !ok {
		return meta.Session{}, nil, cfg, errors.New("控制面尚未配置")
	}
	token := s.sessionToken(r)
	if token == "" {
		return meta.Session{}, control, cfg, meta.ErrNotFound
	}
	session, err := control.Store.Session(r.Context(), token)
	return session, control, cfg, err
}

func (s *Server) authenticated(handler func(http.ResponseWriter, *http.Request, meta.User, *service.Control), admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, control, _, err := s.validSession(r)
		if err != nil || session.User == nil {
			writeError(w, http.StatusUnauthorized, "请先登录")
			return
		}
		if admin && !session.User.IsAdmin {
			writeError(w, http.StatusForbidden, "需要管理员权限")
			return
		}
		if r.Method != http.MethodGet && !meta.SecureEqual(session.CSRF, r.Header.Get("X-CSRF-Token")) {
			writeError(w, http.StatusForbidden, "CSRF 校验失败")
			return
		}
		handler(w, r, *session.User, control)
	}
}

func (s *Server) preauthCSRF(r *http.Request) bool {
	session, _, _, err := s.validSession(r)
	return err == nil && meta.SecureEqual(session.CSRF, r.Header.Get("X-CSRF-Token"))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	control, _, ok := s.Control()
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_configured"})
		return
	}
	if err := control.PG.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "schema_version": postgres.LatestSchemaVersion})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	session, _, _, err := s.validSession(r)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"user": session.User, "csrf_token": session.CSRF, "expires_at": session.Expires})
		return
	}
	newSession, err := s.createSession(r.Context(), w, nil)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "会话服务暂不可用")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": nil, "csrf_token": newSession.CSRF, "expires_at": newSession.Expires})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.preauthCSRF(r) {
		writeError(w, http.StatusForbidden, "CSRF 校验失败")
		return
	}
	var request struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	control, _, ok := s.Control()
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "控制面尚未初始化")
		return
	}
	key := remoteAddress(r) + "|" + request.Username
	s.loginLimit.Lock()
	allowed := s.loginLimit.allow(key)
	s.loginLimit.Unlock()
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "尝试次数过多，请稍后再试")
		return
	}
	user, err := control.Store.User(r.Context(), request.Username)
	if err != nil || !control.Store.VerifyUserPassword(r.Context(), request.Username, request.Password) {
		s.loginLimit.Lock()
		s.loginLimit.hit(key)
		s.loginLimit.Unlock()
		writeError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if user.Disabled {
		writeError(w, http.StatusForbidden, "账号已被禁用")
		return
	}
	_ = control.Store.DeleteSession(r.Context(), s.sessionToken(r))
	session, err := s.createSession(r.Context(), w, &user.Username)
	if err != nil {
		serviceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "csrf_token": session.CSRF, "expires_at": session.Expires})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.preauthCSRF(r) {
		writeError(w, http.StatusForbidden, "CSRF 校验失败")
		return
	}
	control, cfg, ok := s.Control()
	if ok {
		_ = control.Store.DeleteSession(r.Context(), s.sessionToken(r))
	}
	s.clearSessionCookie(w, cfg.SecureCookies)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
