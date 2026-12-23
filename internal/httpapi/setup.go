package httpapi

import (
	"net/http"
	"strings"

	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/postgres"
	"oak-webadmin/internal/service"
	"oak-webadmin/internal/validation"
)

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	control, cfg, ok := s.Control()
	initialized := false
	if ok {
		initialized, _ = control.Store.Initialized(r.Context())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": cfg.Configured, "initialized": initialized,
		"latest_schema_version": postgres.LatestSchemaVersion,
	})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var request struct {
		SetupToken        string `json:"setup_token"`
		PGHost            string `json:"pg_host"`
		PGPort            int    `json:"pg_port"`
		PGAdminUser       string `json:"pg_admin_user"`
		PGAdminPassword   string `json:"pg_admin_password"`
		AuthDatabase      string `json:"auth_database"`
		PublicHost        string `json:"public_host"`
		PublicPort        int    `json:"public_port"`
		SSLMode           string `json:"sslmode"`
		PGSSLRootCert     string `json:"pg_sslrootcert"`
		PGSSLCert         string `json:"pg_sslcert"`
		PGSSLKey          string `json:"pg_sslkey"`
		PublicSSLRootCert string `json:"public_sslrootcert"`
		PublicSSLCert     string `json:"public_sslcert"`
		PublicSSLKey      string `json:"public_sslkey"`
		InitialDatabase   string `json:"initial_database"`
		AdminUsername     string `json:"admin_username"`
		AdminPassword     string `json:"admin_password"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	_, cfg, _ := s.Control()
	if !meta.SecureEqual(s.setupToken, request.SetupToken) {
		writeError(w, http.StatusForbidden, "初始化口令无效")
		return
	}
	if request.PGHost == "" {
		request.PGHost = "127.0.0.1"
	}
	if request.PGPort == 0 {
		request.PGPort = 5432
	}
	if request.PGAdminUser == "" {
		request.PGAdminUser = "postgres"
	}
	if request.AuthDatabase == "" {
		request.AuthDatabase = "postgres"
	}
	if request.SSLMode == "" {
		request.SSLMode = "prefer"
	}
	if request.AdminUsername == "" {
		request.AdminUsername = "admin"
	}
	if request.InitialDatabase == "" {
		request.InitialDatabase = "oak_projects"
	}
	if !validation.Username(request.AdminUsername, true) || request.AdminUsername == "postgres" {
		writeError(w, http.StatusBadRequest, "管理员用户名无效或与 PostgreSQL 管理账号冲突")
		return
	}
	if !validation.Password(request.AdminPassword, request.AdminUsername) {
		writeError(w, http.StatusBadRequest, "管理密码需为 8-128 个字符，且不能包含管理员用户名")
		return
	}
	if !validation.Database(request.InitialDatabase) {
		writeError(w, http.StatusBadRequest, "初始项目库名无效")
		return
	}
	cfg.PGHost = strings.TrimSpace(request.PGHost)
	cfg.PGPort = request.PGPort
	cfg.PGAdminUser = strings.TrimSpace(request.PGAdminUser)
	cfg.PGAdminPass = request.PGAdminPassword
	cfg.AuthDatabase = request.AuthDatabase
	cfg.PublicHost = strings.TrimSpace(request.PublicHost)
	cfg.PublicPort = request.PublicPort
	cfg.SSLMode = request.SSLMode
	cfg.PGSSLRootCert = request.PGSSLRootCert
	cfg.PGSSLCert = request.PGSSLCert
	cfg.PGSSLKey = request.PGSSLKey
	cfg.PublicSSLRootCert = request.PublicSSLRootCert
	cfg.PublicSSLCert = request.PublicSSLCert
	cfg.PublicSSLKey = request.PublicSSLKey
	cfg.Configured = true
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pg := postgres.New(cfg)
	if err := pg.EnsureDatabase(r.Context(), cfg.ControlDatabase); err != nil {
		writeError(w, http.StatusServiceUnavailable, "无法创建控制库，请检查 PostgreSQL 管理账号和连接配置")
		return
	}
	if err := pg.SecureControlDatabase(r.Context()); err != nil {
		serviceError(w, err)
		return
	}
	dsn, err := pg.ControlDSN()
	if err != nil {
		serviceError(w, err)
		return
	}
	store, err := meta.Open(r.Context(), dsn, cfg.DataDir)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "无法初始化控制库")
		return
	}
	control := service.New(store, pg)
	initialized, err := store.Initialized(r.Context())
	if err != nil {
		store.Close()
		serviceError(w, err)
		return
	}
	if initialized {
		store.Close()
		writeError(w, http.StatusConflict, "系统已完成初始化")
		return
	}
	if err := control.CreateDatabase(r.Context(), request.InitialDatabase); err != nil {
		serviceError(w, err)
		return
	}
	if _, err := control.CreateUser(r.Context(), request.AdminUsername, request.AdminPassword, true, []string{}); err != nil {
		serviceError(w, err)
		return
	}
	if err := store.MarkInitialized(r.Context()); err != nil {
		serviceError(w, err)
		return
	}
	if err := cfg.Save(); err != nil {
		serviceError(w, err)
		return
	}
	s.mu.Lock()
	oldControl := s.control
	s.control = control
	s.cfg = cfg
	s.mu.Unlock()
	if oldControl != nil {
		oldControl.Store.Close()
	}
	meta.ClearLocalSetupToken(cfg.DataDir)
	session, err := s.createSession(r.Context(), w, &request.AdminUsername)
	if err != nil {
		serviceError(w, err)
		return
	}
	user, _ := store.User(r.Context(), request.AdminUsername)
	writeJSON(w, http.StatusCreated, map[string]any{"user": user, "csrf_token": session.CSRF})
}
