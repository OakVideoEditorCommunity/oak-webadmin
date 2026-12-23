package meta

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var (
	ErrNotFound  = errors.New("记录不存在")
	ErrConflict  = errors.New("记录已存在")
	ErrLastAdmin = errors.New("最后一个启用中的管理员不能被删除、禁用或降级")
)

const schema = `
CREATE TABLE IF NOT EXISTS control_schema_migrations (
 version INTEGER PRIMARY KEY,
 applied_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
 username TEXT PRIMARY KEY,
 is_admin BOOLEAN NOT NULL DEFAULT FALSE,
 disabled BOOLEAN NOT NULL DEFAULT FALSE,
 created_at BIGINT NOT NULL,
 password_hash TEXT NOT NULL,
 database_password TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS groups (
 name TEXT PRIMARY KEY
);
CREATE TABLE IF NOT EXISTS user_groups (
 username TEXT NOT NULL REFERENCES users(username) ON DELETE CASCADE,
 group_name TEXT NOT NULL REFERENCES groups(name) ON DELETE CASCADE,
 PRIMARY KEY(username, group_name)
);
CREATE TABLE IF NOT EXISTS databases (
 name TEXT PRIMARY KEY,
 created_at BIGINT NOT NULL,
 migrated_at BIGINT,
 schema_version INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS database_user_grants (
 database_name TEXT NOT NULL REFERENCES databases(name) ON DELETE CASCADE,
 username TEXT NOT NULL REFERENCES users(username) ON DELETE CASCADE,
 PRIMARY KEY(database_name, username)
);
CREATE TABLE IF NOT EXISTS database_group_grants (
 database_name TEXT NOT NULL REFERENCES databases(name) ON DELETE CASCADE,
 group_name TEXT NOT NULL REFERENCES groups(name) ON DELETE CASCADE,
 PRIMARY KEY(database_name, group_name)
);
CREATE TABLE IF NOT EXISTS sessions (
 token_hash TEXT PRIMARY KEY,
 username TEXT REFERENCES users(username) ON DELETE CASCADE,
 csrf TEXT NOT NULL,
 expires_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS setup_token (
 id INTEGER PRIMARY KEY CHECK(id=1), token TEXT NOT NULL, expires_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS oidc_states (
 state_hash TEXT PRIMARY KEY,
 verifier TEXT NOT NULL,
 nonce TEXT NOT NULL,
 expires_at BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS metadata (key TEXT PRIMARY KEY, value TEXT NOT NULL);
INSERT INTO control_schema_migrations(version,applied_at) VALUES(1,0) ON CONFLICT(version) DO NOTHING;
`

type sqlDB struct{ *sql.DB }
type sqlTx struct{ *sql.Tx }

func bind(query string) string {
	var output strings.Builder
	output.Grow(len(query) + 8)
	index := 0
	for _, r := range query {
		if r == '?' {
			index++
			output.WriteByte('$')
			output.WriteString(strconv.Itoa(index))
		} else {
			output.WriteRune(r)
		}
	}
	return output.String()
}

func (db *sqlDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return db.DB.ExecContext(ctx, bind(query), args...)
}
func (db *sqlDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return db.DB.QueryContext(ctx, bind(query), args...)
}
func (db *sqlDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return db.DB.QueryRowContext(ctx, bind(query), args...)
}
func (db *sqlDB) BeginTx(ctx context.Context, options *sql.TxOptions) (*sqlTx, error) {
	tx, err := db.DB.BeginTx(ctx, options)
	return &sqlTx{tx}, err
}
func (tx *sqlTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return tx.Tx.ExecContext(ctx, bind(query), args...)
}
func (tx *sqlTx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return tx.Tx.QueryContext(ctx, bind(query), args...)
}
func (tx *sqlTx) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return tx.Tx.QueryRowContext(ctx, bind(query), args...)
}

type Store struct {
	db     *sqlDB
	secret cipher.AEAD
}

func Open(ctx context.Context, dsn, dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dataDir, 0700); err != nil {
		return nil, err
	}
	masterKey, err := loadMasterKey(dataDir)
	if err != nil {
		return nil, err
	}
	secret, err := newSecretCipher(masterKey)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化控制库结构: %w", err)
	}
	return &Store{db: &sqlDB{db}, secret: secret}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func randomToken(bytes int) (string, error) {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func isDuplicate(err error) bool {
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 23505")
}

func (s *Store) Initialized(ctx context.Context) (bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='initialized'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return value == "true", err
}

func (s *Store) EnsureSetupToken(ctx context.Context) (string, error) {
	initialized, err := s.Initialized(ctx)
	if err != nil || initialized {
		return "", err
	}
	var token string
	var expires int64
	err = s.db.QueryRowContext(ctx, "SELECT token,expires_at FROM setup_token WHERE id=1").Scan(&token, &expires)
	if err == nil && time.Now().Unix() < expires {
		return token, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	token, err = randomToken(24)
	if err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO setup_token(id,token,expires_at) VALUES(1,?,?) ON CONFLICT(id) DO UPDATE SET token=excluded.token,expires_at=excluded.expires_at", token, time.Now().Add(24*time.Hour).Unix())
	return token, err
}

func (s *Store) ConsumeSetupToken(ctx context.Context, token string) (bool, error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM setup_token WHERE id=1 AND token=? AND expires_at>?", token, time.Now().Unix())
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (s *Store) MarkInitialized(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO metadata(key,value) VALUES('initialized','true') ON CONFLICT(key) DO UPDATE SET value='true'")
	return err
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var user User
	var created int64
	err := row.Scan(&user.Username, &user.IsAdmin, &user.Disabled, &created)
	user.CreatedAt = time.Unix(created, 0).UTC()
	user.Groups = []string{}
	return user, err
}

const userColumns = "username,is_admin,disabled,created_at"

func (s *Store) User(ctx context.Context, username string) (User, error) {
	user, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE username=?", username))
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	}
	if err != nil {
		return user, err
	}
	groups, err := s.userGroups(ctx, username)
	user.Groups = groups
	return user, err
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+userColumns+" FROM users ORDER BY username")
	if err != nil {
		return nil, err
	}
	users := []User{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		users = append(users, user)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range users {
		groups, err := s.userGroups(ctx, users[i].Username)
		if err != nil {
			return nil, err
		}
		users[i].Groups = groups
	}
	return users, nil
}

func (s *Store) userGroups(ctx context.Context, username string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT group_name FROM user_groups WHERE username=? ORDER BY group_name", username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		groups = append(groups, name)
	}
	return groups, rows.Err()
}

func (s *Store) CreateUser(ctx context.Context, username string, admin bool, passwordHash, databasePassword string) error {
	encrypted, err := encryptSecret(s.secret, databasePassword)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO users(username,is_admin,disabled,created_at,password_hash,database_password) VALUES(?,?,FALSE,?,?,?)", username, admin, time.Now().Unix(), passwordHash, encrypted)
	if isDuplicate(err) {
		return ErrConflict
	}
	return err
}

func (s *Store) VerifyUserPassword(ctx context.Context, username, password string) bool {
	var hash string
	if err := s.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE username=?", username).Scan(&hash); err != nil {
		return false
	}
	return VerifyPassword(hash, password)
}

func (s *Store) SetUserPassword(ctx context.Context, username, passwordHash string) error {
	result, err := s.db.ExecContext(ctx, "UPDATE users SET password_hash=? WHERE username=?", passwordHash, username)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DatabasePassword(ctx context.Context, username string) (string, error) {
	var encrypted string
	if err := s.db.QueryRowContext(ctx, "SELECT database_password FROM users WHERE username=?", username).Scan(&encrypted); errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	} else if err != nil {
		return "", err
	}
	return decryptSecret(s.secret, encrypted)
}

func (s *Store) SetDatabasePassword(ctx context.Context, username, password string) error {
	encrypted, err := encryptSecret(s.secret, password)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, "UPDATE users SET database_password=? WHERE username=?", encrypted, username)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateUser(ctx context.Context, username string, admin *bool, disabled *bool, groups *[]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var currentAdmin, currentDisabled bool
	if err := tx.QueryRowContext(ctx, "SELECT is_admin,disabled FROM users WHERE username=? FOR UPDATE", username).Scan(&currentAdmin, &currentDisabled); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	newAdmin, newDisabled := currentAdmin, currentDisabled
	if admin != nil {
		newAdmin = *admin
	}
	if disabled != nil {
		newDisabled = *disabled
	}
	if currentAdmin && !currentDisabled && (!newAdmin || newDisabled) {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE is_admin=TRUE AND disabled=FALSE").Scan(&count); err != nil {
			return err
		}
		if count <= 1 {
			return ErrLastAdmin
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET is_admin=?,disabled=? WHERE username=?", newAdmin, newDisabled, username); err != nil {
		return err
	}
	if groups != nil {
		if _, err := tx.ExecContext(ctx, "DELETE FROM user_groups WHERE username=?", username); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, group := range *groups {
			if seen[group] {
				continue
			}
			seen[group] = true
			if _, err := tx.ExecContext(ctx, "INSERT INTO user_groups(username,group_name) VALUES(?,?)", username, group); err != nil {
				return fmt.Errorf("用户组 %s: %w", group, err)
			}
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteUser(ctx context.Context, username string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var admin, disabled bool
	if err := tx.QueryRowContext(ctx, "SELECT is_admin,disabled FROM users WHERE username=? FOR UPDATE", username).Scan(&admin, &disabled); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if admin && !disabled {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE is_admin=TRUE AND disabled=FALSE").Scan(&count); err != nil {
			return err
		}
		if count <= 1 {
			return ErrLastAdmin
		}
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM users WHERE username=?", username)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM groups ORDER BY name")
	if err != nil {
		return nil, err
	}
	groups := []Group{}
	for rows.Next() {
		var group Group
		group.Members = []string{}
		if err := rows.Scan(&group.Name); err != nil {
			rows.Close()
			return nil, err
		}
		groups = append(groups, group)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range groups {
		members, err := s.groupMembers(ctx, groups[i].Name)
		if err != nil {
			return nil, err
		}
		groups[i].Members = members
	}
	return groups, nil
}

func (s *Store) groupMembers(ctx context.Context, name string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT username FROM user_groups WHERE group_name=? ORDER BY username", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []string{}
	for rows.Next() {
		var username string
		if err := rows.Scan(&username); err != nil {
			return nil, err
		}
		members = append(members, username)
	}
	return members, rows.Err()
}

func (s *Store) CreateGroup(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO groups(name) VALUES(?)", name)
	if isDuplicate(err) {
		return ErrConflict
	}
	return err
}

func (s *Store) DeleteGroup(ctx context.Context, name string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM groups WHERE name=?", name)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrNotFound
	}
	return nil
}

func scanDatabase(row interface{ Scan(...any) error }) (Database, error) {
	var database Database
	var created int64
	var migrated sql.NullInt64
	err := row.Scan(&database.Name, &created, &migrated, &database.SchemaVersion)
	database.CreatedAt = time.Unix(created, 0).UTC()
	database.Migrated = migrated.Valid
	if migrated.Valid {
		value := time.Unix(migrated.Int64, 0).UTC()
		database.MigratedAt = &value
	}
	return database, err
}

func (s *Store) Database(ctx context.Context, name string) (Database, error) {
	database, err := scanDatabase(s.db.QueryRowContext(ctx, "SELECT name,created_at,migrated_at,schema_version FROM databases WHERE name=?", name))
	if errors.Is(err, sql.ErrNoRows) {
		return database, ErrNotFound
	}
	return database, err
}

func (s *Store) CreateDatabase(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO databases(name,created_at) VALUES(?,?)", name, time.Now().Unix())
	if isDuplicate(err) {
		return ErrConflict
	}
	return err
}

func (s *Store) MarkMigrated(ctx context.Context, name string, version int) error {
	result, err := s.db.ExecContext(ctx, "UPDATE databases SET migrated_at=?,schema_version=? WHERE name=?", time.Now().Unix(), version, name)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListDatabases(ctx context.Context) ([]Database, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name,created_at,migrated_at,schema_version FROM databases ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	databases := []Database{}
	for rows.Next() {
		database, err := scanDatabase(rows)
		if err != nil {
			return nil, err
		}
		databases = append(databases, database)
	}
	return databases, rows.Err()
}

func (s *Store) AccessibleDatabases(ctx context.Context, username string, admin bool) ([]Database, error) {
	if admin {
		return s.ListDatabases(ctx)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT d.name,d.created_at,d.migrated_at,d.schema_version FROM databases d
 LEFT JOIN database_user_grants du ON du.database_name=d.name AND du.username=?
 LEFT JOIN database_group_grants dg ON dg.database_name=d.name
 LEFT JOIN user_groups ug ON ug.group_name=dg.group_name AND ug.username=?
 WHERE du.username IS NOT NULL OR ug.username IS NOT NULL ORDER BY d.name`, username, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	databases := []Database{}
	for rows.Next() {
		database, err := scanDatabase(rows)
		if err != nil {
			return nil, err
		}
		databases = append(databases, database)
	}
	return databases, rows.Err()
}

func (s *Store) Grants(ctx context.Context, database string) (Grants, error) {
	grants := Grants{Users: []string{}, Groups: []string{}}
	if _, err := s.Database(ctx, database); err != nil {
		return grants, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT username FROM database_user_grants WHERE database_name=? ORDER BY username", database)
	if err != nil {
		return grants, err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return grants, err
		}
		grants.Users = append(grants.Users, name)
	}
	rows.Close()
	rows, err = s.db.QueryContext(ctx, "SELECT group_name FROM database_group_grants WHERE database_name=? ORDER BY group_name", database)
	if err != nil {
		return grants, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return grants, err
		}
		grants.Groups = append(grants.Groups, name)
	}
	return grants, rows.Err()
}

func (s *Store) SetGrants(ctx context.Context, database string, grants Grants) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM databases WHERE name=?", database).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM database_user_grants WHERE database_name=?", database); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM database_group_grants WHERE database_name=?", database); err != nil {
		return err
	}
	sort.Strings(grants.Users)
	sort.Strings(grants.Groups)
	for _, username := range grants.Users {
		if _, err := tx.ExecContext(ctx, "INSERT INTO database_user_grants(database_name,username) VALUES(?,?)", database, username); err != nil {
			return fmt.Errorf("用户 %s: %w", username, err)
		}
	}
	for _, group := range grants.Groups {
		if _, err := tx.ExecContext(ctx, "INSERT INTO database_group_grants(database_name,group_name) VALUES(?,?)", database, group); err != nil {
			return fmt.Errorf("用户组 %s: %w", group, err)
		}
	}
	return tx.Commit()
}

func (s *Store) CreateSession(ctx context.Context, username *string) (string, Session, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", Session{}, err
	}
	csrf, err := randomToken(24)
	if err != nil {
		return "", Session{}, err
	}
	expires := time.Now().Add(12 * time.Hour)
	if _, err := s.db.ExecContext(ctx, "INSERT INTO sessions(token_hash,username,csrf,expires_at) VALUES(?,?,?,?)", tokenHash(token), username, csrf, expires.Unix()); err != nil {
		return "", Session{}, err
	}
	return token, Session{CSRF: csrf, Expires: expires}, nil
}

func (s *Store) Session(ctx context.Context, token string) (Session, error) {
	var session Session
	var username sql.NullString
	var expires int64
	err := s.db.QueryRowContext(ctx, "SELECT username,csrf,expires_at FROM sessions WHERE token_hash=?", tokenHash(token)).Scan(&username, &session.CSRF, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return session, ErrNotFound
	}
	if err != nil {
		return session, err
	}
	session.Expires = time.Unix(expires, 0)
	if time.Now().After(session.Expires) {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=?", tokenHash(token))
		return session, ErrNotFound
	}
	if username.Valid {
		session.Username = username.String
		user, err := s.User(ctx, username.String)
		if err != nil {
			return session, ErrNotFound
		}
		if user.Disabled {
			return session, ErrNotFound
		}
		session.User = &user
	}
	return session, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=?", tokenHash(token))
	return err
}

func (s *Store) DeleteUserSessions(ctx context.Context, username string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE username=?", username)
	return err
}

func (s *Store) PruneSessions(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", time.Now().Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM oidc_states WHERE expires_at<=?", time.Now().Unix())
	return err
}

func (s *Store) CreateOIDCState(ctx context.Context) (state, verifier, nonce string, err error) {
	if state, err = randomToken(24); err != nil {
		return
	}
	if verifier, err = randomToken(48); err != nil {
		return
	}
	if nonce, err = randomToken(24); err != nil {
		return
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO oidc_states(state_hash,verifier,nonce,expires_at) VALUES(?,?,?,?)", tokenHash(state), verifier, nonce, time.Now().Add(10*time.Minute).Unix())
	return
}

func (s *Store) ConsumeOIDCState(ctx context.Context, state string) (verifier, nonce string, err error) {
	err = s.db.QueryRowContext(ctx, "DELETE FROM oidc_states WHERE state_hash=? AND expires_at>? RETURNING verifier,nonce", tokenHash(state), time.Now().Unix()).Scan(&verifier, &nonce)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

func SecureEqual(left, right string) bool {
	return len(left) == len(right) && subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func LocalSetupToken(dataDir string) (string, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dataDir, "setup-token")
	if data, err := os.ReadFile(path); err == nil && len(data) >= 32 {
		return strings.TrimSpace(string(data)), nil
	}
	token, err := randomToken(24)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(token+"\n"), 0600); err != nil {
		return "", err
	}
	return token, nil
}

func ClearLocalSetupToken(dataDir string) {
	_ = os.Remove(filepath.Join(dataDir, "setup-token"))
}
