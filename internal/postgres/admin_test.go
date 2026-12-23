package postgres

import (
	"net/url"
	"strings"
	"testing"

	"oak-webadmin/internal/config"
)

func TestConnectionStringContainsNoPassword(t *testing.T) {
	admin := New(config.Config{PublicHost: "db.example.com", PublicPort: 5433, SSLMode: "verify-full"})
	connection := admin.ConnectionString("alice", "oak_projects")
	if connection != "postgresql://alice@db.example.com:5433/oak_projects?sslmode=verify-full" {
		t.Fatalf("unexpected connection string %q", connection)
	}
	if strings.Contains(connection, "password") {
		t.Fatal("connection string contains a password")
	}
}

func TestConnectionStringIncludesTLSCertificatePaths(t *testing.T) {
	admin := New(config.Config{
		PublicHost: "db.example.com", PublicPort: 5432, SSLMode: "verify-full",
		PublicSSLRootCert: "/var/lib/oak/tls/ca.crt", PublicSSLCert: "/var/lib/oak/tls/client.crt", PublicSSLKey: "/var/lib/oak/tls/client.key",
	})
	parsed, err := url.Parse(admin.ConnectionString("alice", "oak_projects"))
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	for key, expected := range map[string]string{
		"sslmode": "verify-full", "sslrootcert": "/var/lib/oak/tls/ca.crt",
		"sslcert": "/var/lib/oak/tls/client.crt", "sslkey": "/var/lib/oak/tls/client.key",
	} {
		if query.Get(key) != expected {
			t.Errorf("%s = %q, want %q", key, query.Get(key), expected)
		}
	}
}

func TestDatabaseRoleIsDeterministicAndBounded(t *testing.T) {
	first := DatabaseRole("oak_projects")
	if first != DatabaseRole("oak_projects") || first == DatabaseRole("oak_feature") {
		t.Fatal("database role mapping is unstable")
	}
	if len(first) > 63 || !strings.HasPrefix(first, "oakdb_") {
		t.Fatalf("invalid role name %q", first)
	}
}
