package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	DataDir             string   `json:"-"`
	PGHost              string   `json:"pg_host"`
	PGPort              int      `json:"pg_port"`
	PGAdminUser         string   `json:"pg_admin_user"`
	PGAdminPass         string   `json:"pg_admin_password"`
	AuthDatabase        string   `json:"auth_database"`
	ControlDatabase     string   `json:"control_database"`
	PublicHost          string   `json:"public_host"`
	PublicPort          int      `json:"public_port"`
	SSLMode             string   `json:"sslmode"`
	PGSSLRootCert       string   `json:"pg_sslrootcert"`
	PGSSLCert           string   `json:"pg_sslcert"`
	PGSSLKey            string   `json:"pg_sslkey"`
	PublicSSLRootCert   string   `json:"public_sslrootcert"`
	PublicSSLCert       string   `json:"public_sslcert"`
	PublicSSLKey        string   `json:"public_sslkey"`
	ListenHost          string   `json:"listen_host"`
	ListenPort          int      `json:"listen_port"`
	SecureCookies       bool     `json:"secure_cookies"`
	OIDCIssuer          string   `json:"oidc_issuer"`
	OIDCClientID        string   `json:"oidc_client_id"`
	OIDCClientSecret    string   `json:"oidc_client_secret"`
	OIDCRedirectURL     string   `json:"oidc_redirect_url"`
	OIDCUsernameClaim   string   `json:"oidc_username_claim"`
	OIDCAutoProvision   bool     `json:"oidc_auto_provision"`
	HeaderAuthEnabled   bool     `json:"header_auth_enabled"`
	HeaderAuthName      string   `json:"header_auth_name"`
	HeaderAutoProvision bool     `json:"header_auto_provision"`
	TrustedProxies      []string `json:"trusted_proxies"`
	Configured          bool     `json:"configured"`
}

func Default(dataDir string) Config {
	if dataDir == "" {
		dataDir = "./data"
	}
	return Config{
		DataDir: dataDir, PGHost: "127.0.0.1", PGPort: 5432,
		PGAdminUser: "postgres", AuthDatabase: "postgres", ControlDatabase: "oak_control", SSLMode: "prefer",
		ListenHost: "127.0.0.1", ListenPort: 8632, OIDCUsernameClaim: "preferred_username", HeaderAuthName: "X-Oak-User",
	}
}

func Load() (Config, error) {
	cfg := Default(os.Getenv("OAK_DATA_DIR"))
	path := filepath.Join(cfg.DataDir, "config.json")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, err
	}
	if err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("读取 config.json: %w", err)
		}
		cfg.DataDir = filepath.Dir(path)
	}
	applyEnv(&cfg)
	return cfg, cfg.Validate()
}

func applyEnv(cfg *Config) {
	values := map[string]*string{
		"OAK_PG_HOST": &cfg.PGHost, "OAK_PG_ADMIN_USER": &cfg.PGAdminUser,
		"OAK_PG_ADMIN_PASSWORD": &cfg.PGAdminPass, "OAK_AUTH_DATABASE": &cfg.AuthDatabase,
		"OAK_CONTROL_DATABASE": &cfg.ControlDatabase,
		"OAK_PUBLIC_HOST":      &cfg.PublicHost, "OAK_SSLMODE": &cfg.SSLMode,
		"OAK_PG_SSLROOTCERT": &cfg.PGSSLRootCert, "OAK_PG_SSLCERT": &cfg.PGSSLCert,
		"OAK_PG_SSLKEY": &cfg.PGSSLKey, "OAK_PUBLIC_SSLROOTCERT": &cfg.PublicSSLRootCert,
		"OAK_PUBLIC_SSLCERT": &cfg.PublicSSLCert, "OAK_PUBLIC_SSLKEY": &cfg.PublicSSLKey,
		"OAK_LISTEN_HOST": &cfg.ListenHost, "OAK_OIDC_ISSUER": &cfg.OIDCIssuer,
		"OAK_OIDC_CLIENT_ID": &cfg.OIDCClientID, "OAK_OIDC_CLIENT_SECRET": &cfg.OIDCClientSecret,
		"OAK_OIDC_REDIRECT_URL": &cfg.OIDCRedirectURL, "OAK_OIDC_USERNAME_CLAIM": &cfg.OIDCUsernameClaim,
		"OAK_HEADER_AUTH_NAME": &cfg.HeaderAuthName,
	}
	for key, target := range values {
		if value, ok := os.LookupEnv(key); ok {
			*target = value
		}
	}
	ints := map[string]*int{
		"OAK_PG_PORT": &cfg.PGPort, "OAK_PUBLIC_PORT": &cfg.PublicPort,
		"OAK_LISTEN_PORT": &cfg.ListenPort,
	}
	for key, target := range ints {
		if value, ok := os.LookupEnv(key); ok {
			if parsed, err := strconv.Atoi(value); err == nil {
				*target = parsed
			}
		}
	}
	if value, ok := os.LookupEnv("OAK_SECURE_COOKIES"); ok {
		cfg.SecureCookies = value == "1" || strings.EqualFold(value, "true")
	}
	for key, target := range map[string]*bool{
		"OAK_OIDC_AUTO_PROVISION":   &cfg.OIDCAutoProvision,
		"OAK_HEADER_AUTH_ENABLED":   &cfg.HeaderAuthEnabled,
		"OAK_HEADER_AUTO_PROVISION": &cfg.HeaderAutoProvision,
	} {
		if value, ok := os.LookupEnv(key); ok {
			*target = value == "1" || strings.EqualFold(value, "true")
		}
	}
	if value, ok := os.LookupEnv("OAK_TRUSTED_PROXIES"); ok {
		cfg.TrustedProxies = nil
		for _, proxy := range strings.Split(value, ",") {
			if proxy = strings.TrimSpace(proxy); proxy != "" {
				cfg.TrustedProxies = append(cfg.TrustedProxies, proxy)
			}
		}
	}
	if _, ok := os.LookupEnv("OAK_PG_HOST"); ok {
		cfg.Configured = true
	}
}

func (c Config) AdvertisedHost() string {
	if c.PublicHost != "" {
		return c.PublicHost
	}
	return c.PGHost
}

func (c Config) AdvertisedPort() int {
	if c.PublicPort != 0 {
		return c.PublicPort
	}
	return c.PGPort
}

func (c Config) Validate() error {
	if c.PGHost == "" || c.PGPort < 1 || c.PGPort > 65535 || c.PGAdminUser == "" {
		return errors.New("PostgreSQL 地址、端口或管理账号无效")
	}
	if c.AdvertisedPort() < 1 || c.AdvertisedPort() > 65535 || c.ListenPort < 1 || c.ListenPort > 65535 {
		return errors.New("服务端口无效")
	}
	switch c.SSLMode {
	case "disable", "prefer", "require", "verify-ca", "verify-full":
	default:
		return errors.New("sslmode 无效")
	}
	if (c.PGSSLCert == "") != (c.PGSSLKey == "") || (c.PublicSSLCert == "") != (c.PublicSSLKey == "") {
		return errors.New("TLS 客户端证书和私钥必须同时配置")
	}
	if (c.OIDCIssuer != "") != (c.OIDCClientID != "") {
		return errors.New("OIDC issuer 和 client ID 必须同时配置")
	}
	if c.HeaderAuthEnabled && len(c.TrustedProxies) == 0 {
		return errors.New("请求头代认证必须配置受信代理")
	}
	return nil
}

func (c Config) Save() error {
	if err := c.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(c.DataDir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(c.DataDir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path := filepath.Join(c.DataDir, "config.json")
	tmp, err := os.CreateTemp(c.DataDir, ".config-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
