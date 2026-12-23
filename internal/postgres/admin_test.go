package postgres

import (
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

func TestDatabaseRoleIsDeterministicAndBounded(t *testing.T) {
	first := DatabaseRole("oak_projects")
	if first != DatabaseRole("oak_projects") || first == DatabaseRole("oak_feature") {
		t.Fatal("database role mapping is unstable")
	}
	if len(first) > 63 || !strings.HasPrefix(first, "oakdb_") {
		t.Fatalf("invalid role name %q", first)
	}
}
