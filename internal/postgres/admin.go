package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"oak-webadmin/internal/config"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const LatestSchemaVersion = 1

var ErrUnavailable = errors.New("PostgreSQL 暂不可用")

type Admin struct {
	cfg config.Config
}

func New(cfg config.Config) *Admin { return &Admin{cfg: cfg} }

func identifier(name string) string { return pgx.Identifier{name}.Sanitize() }

func literal(value string) (string, error) {
	if strings.ContainsRune(value, '\x00') {
		return "", errors.New("密码包含无效字符")
	}
	return "'" + strings.ReplaceAll(value, "'", "''") + "'", nil
}

func (a *Admin) connectionConfig(database string) (*pgx.ConnConfig, error) {
	target := url.URL{Scheme: "postgres", Host: net.JoinHostPort(a.cfg.PGHost, strconv.Itoa(a.cfg.PGPort)), Path: "/" + database}
	if a.cfg.PGAdminUser != "" {
		target.User = url.UserPassword(a.cfg.PGAdminUser, a.cfg.PGAdminPass)
	}
	query := target.Query()
	query.Set("sslmode", a.cfg.SSLMode)
	query.Set("connect_timeout", "8")
	query.Set("application_name", "oak-webadmin")
	setTLSParameters(query, a.cfg.PGSSLRootCert, a.cfg.PGSSLCert, a.cfg.PGSSLKey)
	target.RawQuery = query.Encode()
	cfg, err := pgx.ParseConfig(target.String())
	if err != nil {
		return nil, err
	}
	cfg.ConnectTimeout = 8 * time.Second
	return cfg, nil
}

func (a *Admin) connect(ctx context.Context, database string) (*pgx.Conn, error) {
	cfg, err := a.connectionConfig(database)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, sanitizeError(err))
	}
	return conn, nil
}

func sanitizeError(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	message := err.Error()
	if strings.Contains(message, "password") {
		return "数据库连接失败"
	}
	return message
}

func (a *Admin) ControlDSN() (string, error) {
	cfg, err := a.connectionConfig(a.cfg.ControlDatabase)
	if err != nil {
		return "", err
	}
	return cfg.ConnString(), nil
}

func (a *Admin) Ping(ctx context.Context) error {
	conn, err := a.connect(ctx, a.cfg.ControlDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return conn.Ping(ctx)
}

func (a *Admin) EnsureDatabase(ctx context.Context, name string) error {
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		conn, err = a.connect(ctx, "template1")
		if err != nil {
			return err
		}
	}
	defer conn.Close(ctx)
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname=$1)", name).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err = conn.Exec(ctx, "CREATE DATABASE "+identifier(name))
	return err
}

func (a *Admin) SecureControlDatabase(ctx context.Context) error {
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "REVOKE CONNECT ON DATABASE "+identifier(a.cfg.ControlDatabase)+" FROM PUBLIC")
	return err
}

func DatabaseRole(database string) string {
	sum := sha256.Sum256([]byte("oak-webadmin-database-v1\x00" + database))
	return "oakdb_" + hex.EncodeToString(sum[:8])
}

func (a *Admin) ensureDatabaseRole(ctx context.Context, database string) error {
	role := DatabaseRole(database)
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	var exists, unsafe bool
	err = conn.QueryRow(ctx, `SELECT TRUE,
 rolcanlogin OR rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR
 EXISTS(SELECT 1 FROM pg_auth_members WHERE member=pg_roles.oid)
 FROM pg_roles WHERE rolname=$1`, role).Scan(&exists, &unsafe)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = conn.Exec(ctx, "CREATE ROLE "+identifier(role)+" NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS")
		return err
	}
	if err != nil {
		return err
	}
	if unsafe {
		return fmt.Errorf("数据库权限角色 %s 已存在且具有额外权限或成员", role)
	}
	_, err = conn.Exec(ctx, "GRANT CONNECT ON DATABASE "+identifier(database)+" TO "+identifier(role))
	return err
}

func (a *Admin) Migrate(ctx context.Context, database string) (int, error) {
	if err := a.ensureDatabaseRole(ctx, database); err != nil {
		return 0, err
	}
	conn, err := a.connect(ctx, database)
	if err != nil {
		return 0, err
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL search_path TO public"); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS oak_schema_migrations (
 version INTEGER PRIMARY KEY,
 applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
)`); err != nil {
		return 0, err
	}
	var current int
	if err := tx.QueryRow(ctx, "SELECT COALESCE(MAX(version),0) FROM oak_schema_migrations").Scan(&current); err != nil {
		return 0, err
	}
	if current > LatestSchemaVersion {
		return current, fmt.Errorf("项目库结构版本 %d 高于控制面支持的版本 %d", current, LatestSchemaVersion)
	}
	role := identifier(DatabaseRole(database))
	if _, err := tx.Exec(ctx, "REVOKE CREATE ON SCHEMA public FROM PUBLIC"); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "REVOKE CREATE ON SCHEMA public FROM "+role); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "GRANT USAGE ON SCHEMA public TO "+role); err != nil {
		return 0, err
	}
	if current < 1 {
		for _, statement := range QuercusDDL {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return 0, fmt.Errorf("执行项目库版本 1 迁移: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, "INSERT INTO oak_schema_migrations(version) VALUES(1)"); err != nil {
			return 0, err
		}
	}
	if err := validateQuercusSchema(ctx, tx); err != nil {
		return 0, fmt.Errorf("项目库结构与 Quercus 不兼容: %w", err)
	}
	for _, table := range QuercusTables {
		quoted := identifier(table)
		if _, err := tx.Exec(ctx, "REVOKE ALL ON TABLE "+quoted+" FROM PUBLIC"); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, "GRANT SELECT,INSERT,UPDATE,DELETE ON TABLE "+quoted+" TO "+role); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, "REVOKE ALL ON TABLE oak_schema_migrations FROM PUBLIC"); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "REVOKE ALL ON TABLE oak_schema_migrations FROM "+role); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT c.oid::regclass::text FROM pg_class c
 JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE c.oid=pg_get_serial_sequence('public.projects','id')::regclass`)
	if err != nil {
		return 0, err
	}
	sequences, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	for _, sequence := range sequences {
		parts := strings.Split(sequence, ".")
		quoted := pgx.Identifier(parts).Sanitize()
		if _, err := tx.Exec(ctx, "GRANT USAGE ON SEQUENCE "+quoted+" TO "+role); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return LatestSchemaVersion, nil
}

func (a *Admin) SchemaVersion(ctx context.Context, database string) (int, error) {
	conn, err := a.connect(ctx, database)
	if err != nil {
		return 0, err
	}
	defer conn.Close(ctx)
	var version int
	err = conn.QueryRow(ctx, "SELECT COALESCE(MAX(version),0) FROM public.oak_schema_migrations").Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return version, err
}

func (a *Admin) RoleExists(ctx context.Context, username string) (bool, error) {
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return false, err
	}
	defer conn.Close(ctx)
	var exists bool
	return exists, conn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1)", username).Scan(&exists)
}

func (a *Admin) CreateRole(ctx context.Context, username, password string) error {
	exists, err := a.RoleExists(ctx, username)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("PostgreSQL 角色 %s 已存在", username)
	}
	passwordLiteral, err := literal(password)
	if err != nil {
		return err
	}
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "CREATE ROLE "+identifier(username)+" LOGIN PASSWORD "+passwordLiteral+
		" NOSUPERUSER NOCREATEDB NOCREATEROLE INHERIT NOREPLICATION NOBYPASSRLS")
	return err
}

func (a *Admin) SetPassword(ctx context.Context, username, password string) error {
	passwordLiteral, err := literal(password)
	if err != nil {
		return err
	}
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "ALTER ROLE "+identifier(username)+" WITH PASSWORD "+passwordLiteral); err != nil {
		return err
	}
	return a.terminateSessions(ctx, username)
}

func (a *Admin) terminateSessions(ctx context.Context, username string) error {
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename=$1 AND pid<>pg_backend_pid()", username)
	return err
}

func (a *Admin) SetLogin(ctx context.Context, username string, enabled bool) error {
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	option := "NOLOGIN"
	if enabled {
		option = "LOGIN"
	}
	if _, err := conn.Exec(ctx, "ALTER ROLE "+identifier(username)+" WITH "+option); err != nil {
		return err
	}
	if !enabled {
		return a.terminateSessions(ctx, username)
	}
	return nil
}

func (a *Admin) DropRole(ctx context.Context, username string) error {
	if err := a.terminateSessions(ctx, username); err != nil {
		return err
	}
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "DROP ROLE "+identifier(username))
	return err
}

func (a *Admin) SyncAccess(ctx context.Context, access map[string]map[string]bool) error {
	conn, err := a.connect(ctx, a.cfg.AuthDatabase)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	for database, users := range access {
		role := DatabaseRole(database)
		for username, allowed := range users {
			statement := "REVOKE " + identifier(role) + " FROM " + identifier(username)
			if allowed {
				statement = "GRANT " + identifier(role) + " TO " + identifier(username)
			}
			if _, err := conn.Exec(ctx, statement); err != nil {
				return fmt.Errorf("同步 %s 对 %s 的权限: %w", username, database, err)
			}
		}
	}
	return nil
}

func setTLSParameters(query url.Values, rootCert, cert, key string) {
	if rootCert != "" {
		query.Set("sslrootcert", rootCert)
	}
	if cert != "" {
		query.Set("sslcert", cert)
	}
	if key != "" {
		query.Set("sslkey", key)
	}
}

func (a *Admin) ConnectionString(username, database string) string {
	host := net.JoinHostPort(a.cfg.AdvertisedHost(), strconv.Itoa(a.cfg.AdvertisedPort()))
	target := url.URL{Scheme: "postgresql", User: url.User(username), Host: host, Path: "/" + database}
	query := target.Query()
	query.Set("sslmode", a.cfg.SSLMode)
	setTLSParameters(query, a.cfg.PublicSSLRootCert, a.cfg.PublicSSLCert, a.cfg.PublicSSLKey)
	target.RawQuery = query.Encode()
	return target.String()
}
