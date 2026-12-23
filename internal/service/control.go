package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"sync"

	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/postgres"
)

type Control struct {
	Store *meta.Store
	PG    *postgres.Admin
	mu    sync.Mutex
}

func New(store *meta.Store, pg *postgres.Admin) *Control {
	return &Control{Store: store, PG: pg}
}

func GeneratePassword() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func (c *Control) CreateUser(ctx context.Context, username, password string, admin bool, groups []string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	temporary := password == ""
	if temporary {
		var err error
		password, err = GeneratePassword()
		if err != nil {
			return "", err
		}
	}
	hash, err := meta.HashPassword(password)
	if err != nil {
		return "", err
	}
	databasePassword, err := GeneratePassword()
	if err != nil {
		return "", err
	}
	if err := c.PG.CreateRole(ctx, username, databasePassword); err != nil {
		return "", err
	}
	if err := c.Store.CreateUser(ctx, username, admin, hash, databasePassword); err != nil {
		_ = c.PG.DropRole(context.Background(), username)
		return "", err
	}
	if err := c.Store.UpdateUser(ctx, username, nil, nil, &groups); err != nil {
		return "", err
	}
	if err := c.syncAll(ctx); err != nil {
		return "", err
	}
	if temporary {
		return password, nil
	}
	return "", nil
}

func (c *Control) EnsureExternalUser(ctx context.Context, username string) (meta.User, error) {
	user, err := c.Store.User(ctx, username)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, meta.ErrNotFound) {
		return user, err
	}
	password, err := GeneratePassword()
	if err != nil {
		return user, err
	}
	if _, err := c.CreateUser(ctx, username, password, false, []string{}); err != nil {
		if errors.Is(err, meta.ErrConflict) {
			return c.Store.User(ctx, username)
		}
		return user, err
	}
	return c.Store.User(ctx, username)
}

func (c *Control) DeleteUser(ctx context.Context, username string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.Store.User(ctx, username); err != nil {
		return err
	}
	if err := c.Store.DeleteUser(ctx, username); err != nil {
		return err
	}
	if err := c.PG.DropRole(ctx, username); err != nil {
		return fmt.Errorf("账号记录已删除，但 PostgreSQL 角色删除失败: %w", err)
	}
	return nil
}

func (c *Control) UpdateUser(ctx context.Context, username string, admin, disabled *bool, groups *[]string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	before, err := c.Store.User(ctx, username)
	if err != nil {
		return err
	}
	if disabled != nil && *disabled != before.Disabled {
		if err := c.PG.SetLogin(ctx, username, !*disabled); err != nil {
			return err
		}
	}
	if err := c.Store.UpdateUser(ctx, username, admin, disabled, groups); err != nil {
		if disabled != nil && *disabled != before.Disabled {
			_ = c.PG.SetLogin(context.Background(), username, !before.Disabled)
		}
		return err
	}
	if disabled != nil && *disabled {
		_ = c.Store.DeleteUserSessions(ctx, username)
	}
	if admin != nil || groups != nil {
		return c.syncAll(ctx)
	}
	return nil
}

func (c *Control) ResetManagementPassword(ctx context.Context, username, password string) (string, error) {
	temporary := password == ""
	if temporary {
		var err error
		password, err = GeneratePassword()
		if err != nil {
			return "", err
		}
	}
	hash, err := meta.HashPassword(password)
	if err != nil {
		return "", err
	}
	if err := c.Store.SetUserPassword(ctx, username, hash); err != nil {
		return "", err
	}
	if err := c.Store.DeleteUserSessions(ctx, username); err != nil {
		return "", err
	}
	if temporary {
		return password, nil
	}
	return "", nil
}

func (c *Control) ChangeManagementPassword(ctx context.Context, username, oldPassword, newPassword string) error {
	if !c.Store.VerifyUserPassword(ctx, username, oldPassword) {
		return errors.New("当前密码不正确")
	}
	hash, err := meta.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return c.Store.SetUserPassword(ctx, username, hash)
}

func (c *Control) DatabaseCredentials(ctx context.Context, username string) (string, error) {
	return c.Store.DatabasePassword(ctx, username)
}

func (c *Control) RegenerateDatabasePassword(ctx context.Context, username string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	oldPassword, err := c.Store.DatabasePassword(ctx, username)
	if err != nil {
		return "", err
	}
	newPassword, err := GeneratePassword()
	if err != nil {
		return "", err
	}
	if err := c.PG.SetPassword(ctx, username, newPassword); err != nil {
		return "", err
	}
	if err := c.Store.SetDatabasePassword(ctx, username, newPassword); err != nil {
		_ = c.PG.SetPassword(context.Background(), username, oldPassword)
		return "", err
	}
	return newPassword, nil
}

func (c *Control) CreateDatabase(ctx context.Context, name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.PG.EnsureDatabase(ctx, name); err != nil {
		return err
	}
	if err := c.Store.CreateDatabase(ctx, name); err != nil {
		return err
	}
	version, err := c.PG.Migrate(ctx, name)
	if err != nil {
		return err
	}
	if err := c.Store.MarkMigrated(ctx, name, version); err != nil {
		return err
	}
	return c.syncAll(ctx)
}

func (c *Control) MigrateDatabase(ctx context.Context, name string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.Store.Database(ctx, name); err != nil {
		return 0, err
	}
	version, err := c.PG.Migrate(ctx, name)
	if err != nil {
		return 0, err
	}
	if err := c.Store.MarkMigrated(ctx, name, version); err != nil {
		return 0, err
	}
	return version, c.syncAll(ctx)
}

func (c *Control) SetGrants(ctx context.Context, database string, grants meta.Grants) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.Store.SetGrants(ctx, database, grants); err != nil {
		return err
	}
	return c.syncAll(ctx)
}

func (c *Control) CreateGroup(ctx context.Context, name string) error {
	return c.Store.CreateGroup(ctx, name)
}

func (c *Control) DeleteGroup(ctx context.Context, name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.Store.DeleteGroup(ctx, name); err != nil {
		return err
	}
	return c.syncAll(ctx)
}

func (c *Control) SyncAccess(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.syncAll(ctx)
}

func (c *Control) syncAll(ctx context.Context) error {
	users, err := c.Store.ListUsers(ctx)
	if err != nil {
		return err
	}
	databases, err := c.Store.ListDatabases(ctx)
	if err != nil {
		return err
	}
	access := make(map[string]map[string]bool, len(databases))
	for _, database := range databases {
		grants, err := c.Store.Grants(ctx, database.Name)
		if err != nil {
			return err
		}
		direct := make(map[string]bool, len(grants.Users))
		for _, username := range grants.Users {
			direct[username] = true
		}
		groups := make(map[string]bool, len(grants.Groups))
		for _, group := range grants.Groups {
			groups[group] = true
		}
		allowedUsers := make(map[string]bool, len(users))
		for _, user := range users {
			allowed := user.IsAdmin || direct[user.Username]
			if !allowed {
				for _, group := range user.Groups {
					if groups[group] {
						allowed = true
						break
					}
				}
			}
			allowedUsers[user.Username] = allowed
		}
		access[database.Name] = allowedUsers
	}
	return c.PG.SyncAccess(ctx, access)
}

type Connection struct {
	Database         string `json:"database"`
	ConnectionString string `json:"connection_string"`
	Username         string `json:"username"`
	Password         string `json:"password"`
	SchemaVersion    int    `json:"schema_version"`
}

func (c *Control) Connections(ctx context.Context, user meta.User, requested string) ([]Connection, error) {
	databases, err := c.Store.AccessibleDatabases(ctx, user.Username, user.IsAdmin)
	if err != nil {
		return nil, err
	}
	password, err := c.Store.DatabasePassword(ctx, user.Username)
	if err != nil {
		return nil, err
	}
	connections := []Connection{}
	for _, database := range databases {
		if requested != "" && database.Name != requested {
			continue
		}
		if database.SchemaVersion != postgres.LatestSchemaVersion {
			continue
		}
		connections = append(connections, Connection{
			Database: database.Name, ConnectionString: c.PG.ConnectionString(user.Username, database.Name),
			Username: user.Username, Password: password, SchemaVersion: database.SchemaVersion,
		})
	}
	if requested != "" && len(connections) == 0 {
		for _, database := range databases {
			if database.Name == requested {
				return nil, fmt.Errorf("数据库 %s 尚未完成兼容迁移", requested)
			}
		}
		return nil, errors.New("没有该数据库的访问权限")
	}
	sort.Slice(connections, func(i, j int) bool { return connections[i].Database < connections[j].Database })
	return connections, nil
}
