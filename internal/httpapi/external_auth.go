package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"oak-webadmin/internal/config"
	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/service"
	"oak-webadmin/internal/validation"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var errExternalDisabled = errors.New("账号已被禁用")

func (s *Server) trustedUsername(r *http.Request) string {
	_, cfg, _ := s.Control()
	if !cfg.HeaderAuthEnabled {
		return ""
	}
	address, err := netip.ParseAddr(remoteAddress(r))
	if err != nil {
		return ""
	}
	trusted := false
	for _, proxy := range cfg.TrustedProxies {
		if prefix, err := netip.ParsePrefix(proxy); err == nil && prefix.Contains(address) {
			trusted = true
			break
		}
		if expected, err := netip.ParseAddr(proxy); err == nil && expected == address {
			trusted = true
			break
		}
	}
	if !trusted {
		return ""
	}
	username := strings.TrimSpace(r.Header.Get(cfg.HeaderAuthName))
	if !validation.Username(username, true) {
		return ""
	}
	return username
}

func usernameFromClaims(claims map[string]any, claim string) (string, error) {
	value, ok := claims[claim].(string)
	username := strings.TrimSpace(value)
	if !ok || !validation.Username(username, true) {
		return "", errors.New("OIDC 用户名声明缺失或格式不受支持")
	}
	return username, nil
}

func (s *Server) authMethods(w http.ResponseWriter, r *http.Request) {
	_, cfg, _ := s.Control()
	writeJSON(w, http.StatusOK, map[string]bool{
		"local": true, "oidc": cfg.OIDCIssuer != "" && cfg.OIDCClientID != "", "header": cfg.HeaderAuthEnabled,
	})
}

func (s *Server) externalUser(r *http.Request, username string, autoProvision bool) (meta.User, *service.Control, error) {
	control, _, ok := s.Control()
	if !ok {
		return meta.User{}, nil, errors.New("控制面尚未初始化")
	}
	user, err := control.Store.User(r.Context(), username)
	if errors.Is(err, meta.ErrNotFound) && autoProvision && validation.Username(username, false) {
		user, err = control.EnsureExternalUser(r.Context(), username)
	}
	if err != nil {
		return meta.User{}, control, errors.New("外部账号尚未在控制面中登记")
	}
	if user.Disabled {
		return meta.User{}, control, errExternalDisabled
	}
	return user, control, nil
}

func (s *Server) externalSession(w http.ResponseWriter, r *http.Request, user meta.User, control *service.Control) error {
	_ = control.Store.DeleteSession(r.Context(), s.sessionToken(r))
	session, err := s.createSession(r.Context(), w, &user.Username)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "csrf_token": session.CSRF, "expires_at": session.Expires})
	return nil
}

func (s *Server) headerLogin(w http.ResponseWriter, r *http.Request) {
	if !s.preauthCSRF(r) {
		writeError(w, http.StatusForbidden, "CSRF 校验失败")
		return
	}
	username := s.trustedUsername(r)
	if username == "" {
		writeError(w, http.StatusForbidden, "请求来自未受信任的代理或缺少身份头")
		return
	}
	_, cfg, _ := s.Control()
	user, control, err := s.externalUser(r, username, cfg.HeaderAutoProvision)
	if err != nil {
		writeError(w, http.StatusForbidden, err.Error())
		return
	}
	if err := s.externalSession(w, r, user, control); err != nil {
		serviceError(w, err)
	}
}

func (s *Server) provider(ctx context.Context, cfg config.Config) (*oidc.Provider, error) {
	s.oidcMu.Lock()
	defer s.oidcMu.Unlock()
	if s.oidcProvider != nil && s.oidcIssuer == cfg.OIDCIssuer {
		return s.oidcProvider, nil
	}
	provider, err := oidc.NewProvider(ctx, cfg.OIDCIssuer)
	if err != nil {
		return nil, err
	}
	s.oidcProvider = provider
	s.oidcIssuer = cfg.OIDCIssuer
	return provider, nil
}

func oidcRedirectURL(r *http.Request, cfg config.Config) string {
	if cfg.OIDCRedirectURL != "" {
		return cfg.OIDCRedirectURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: r.Host, Path: "/api/v1/auth/oidc/callback"}).String()
}

func oauthConfig(cfg config.Config, provider *oidc.Provider, r *http.Request) oauth2.Config {
	return oauth2.Config{
		ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
		Endpoint: provider.Endpoint(), RedirectURL: oidcRedirectURL(r, cfg),
		Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
	}
}

func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) {
	control, cfg, ok := s.Control()
	if !ok || cfg.OIDCIssuer == "" || cfg.OIDCClientID == "" {
		writeError(w, http.StatusNotFound, "OIDC 未配置")
		return
	}
	provider, err := s.provider(r.Context(), cfg)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "OIDC 服务暂不可用")
		return
	}
	state, verifier, nonce, err := control.Store.CreateOIDCState(r.Context())
	if err != nil {
		serviceError(w, err)
		return
	}
	oauth := oauthConfig(cfg, provider, r)
	http.Redirect(w, r, oauth.AuthCodeURL(state, oauth2.AccessTypeOnline,
		oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce)), http.StatusFound)
}

func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	control, cfg, ok := s.Control()
	if !ok || cfg.OIDCIssuer == "" || cfg.OIDCClientID == "" {
		writeError(w, http.StatusNotFound, "OIDC 未配置")
		return
	}
	fail := func(err error) {
		_ = err
		http.Redirect(w, r, "/login?error=oidc", http.StatusSeeOther)
	}
	if r.URL.Query().Get("error") != "" || r.URL.Query().Get("code") == "" {
		fail(errors.New("OIDC 登录被拒绝"))
		return
	}
	verifier, nonce, err := control.Store.ConsumeOIDCState(r.Context(), r.URL.Query().Get("state"))
	if err != nil {
		fail(err)
		return
	}
	provider, err := s.provider(r.Context(), cfg)
	if err != nil {
		fail(err)
		return
	}
	oauth := oauthConfig(cfg, provider, r)
	token, err := oauth.Exchange(r.Context(), r.URL.Query().Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		fail(err)
		return
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		fail(errors.New("OIDC 响应缺少 ID Token"))
		return
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: cfg.OIDCClientID}).Verify(r.Context(), rawIDToken)
	if err != nil {
		fail(err)
		return
	}
	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		fail(err)
		return
	}
	if claims["nonce"] != nonce {
		fail(errors.New("OIDC nonce 不匹配"))
		return
	}
	username, err := usernameFromClaims(claims, cfg.OIDCUsernameClaim)
	if err != nil {
		fail(err)
		return
	}
	user, control, err := s.externalUser(r, username, cfg.OIDCAutoProvision)
	if err != nil {
		fail(err)
		return
	}
	_ = control.Store.DeleteSession(r.Context(), s.sessionToken(r))
	if _, err := s.createSession(r.Context(), w, &user.Username); err != nil {
		fail(err)
		return
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}

func (s *Server) requireHeaderConnectionUser(r *http.Request) (string, error) {
	username := s.trustedUsername(r)
	if username == "" {
		return "", fmt.Errorf("请求头代认证不可用")
	}
	return username, nil
}
