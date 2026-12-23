# Oak 控制面 API

基础路径为 `/api`。除初始化状态、认证方式、OIDC 和 `/v2/connect` 外，管理接口均需要 HttpOnly 会话 Cookie。所有响应为 JSON，错误形式为 `{"error":"描述"}`。

## 通用约定

- 会话有效期 12 小时，Cookie 名为 `oak_session`，SameSite=Strict；HTTPS 下必须启用 Secure。
- 先调用 `GET /v1/session` 获取 `csrf_token`，之后所有非 GET 会话请求携带 `X-CSRF-Token`。
- `/v2/connect` 不使用会话 Cookie 或 CSRF，但有限速。
- 密码、数据库凭据和临时密码响应均为 `Cache-Control: no-store`。
- 管理密码 8-128 个字符且不能包含用户名；数据库密码由服务生成，不能自定义。
- 普通用户名匹配 `^[a-z][a-z0-9_]{2,31}$`，数据库名匹配 `^[a-z][a-z0-9_]{0,62}$`。

## 初始化与健康

### `GET /v1/setup/status`

返回 `configured`、`initialized` 和 `latest_schema_version`。

### `POST /v1/setup`

```json
{
  "setup_token":"终端中的一次性口令",
  "pg_host":"127.0.0.1",
  "pg_port":5432,
  "pg_admin_user":"postgres",
  "pg_admin_password":"PostgreSQL 管理密码",
  "auth_database":"postgres",
  "public_host":"db.example.com",
  "public_port":5432,
  "sslmode":"prefer",
  "pg_sslrootcert":"/var/lib/oak/tls/ca.crt",
  "pg_sslcert":"",
  "pg_sslkey":"",
  "public_sslrootcert":"/etc/oak/tls/ca.crt",
  "public_sslcert":"",
  "public_sslkey":"",
  "initial_database":"oak_projects",
  "admin_username":"admin",
  "admin_password":"管理密码"
}
```

创建控制库、初始项目库、Quercus 版本 1 结构和首个管理员，并返回管理员会话。仅可成功执行一次。

`pg_sslrootcert`、`pg_sslcert`、`pg_sslkey` 是控制面容器内的 TLS 文件路径；`public_sslrootcert`、`public_sslcert`、`public_sslkey` 是 Oak 客户端机器上的路径，会写入连接串。两组客户端证书和私钥均必须成对配置，仅 CA 校验时留空。

### `GET /v1/health`

正常：`200 {"status":"ok","schema_version":1}`。未配置或数据库不可用返回 `503`。

## 认证

### `GET /v1/auth/methods`

返回 `local`、`oidc`、`header` 三个布尔值。

### `GET /v1/session`

创建或读取会话：

```json
{"user":null,"csrf_token":"...","expires_at":"2026-12-23T12:00:00Z"}
```

已登录时 `user` 包含 `username`、`is_admin`、`disabled`、`groups`、`created_at`。

### `POST /v1/session/login`

需要预登录会话的 CSRF。请求 `{"username":"alice","password":"管理密码"}`；成功返回用户和新的 `csrf_token`，并轮换会话 Cookie。

### `POST /v1/session/header`

需要预登录 CSRF 和来自受信代理的身份头。无 JSON 请求体。成功时创建或登录对应账号并返回会话。

### OIDC

- `GET /v1/auth/oidc/start`：创建一次性 state、PKCE verifier 和 nonce，重定向到身份提供方。
- `GET /v1/auth/oidc/callback?code=...&state=...`：交换并验证令牌，创建会话后重定向到 `/account`。

### `POST /v1/session/logout`

需要 CSRF。删除当前会话并清除 Cookie。

## Oak 多数据库连接

### `POST /v2/connect`

本地密码请求：

```json
{"username":"alice","password":"管理密码","database":"可选的数据库名"}
```

受信代理请求可省略密码，并携带 `X-Oak-User: alice`。`database` 为空时返回所有已授权且结构版本兼容的项目库。

`200`：

```json
{
  "databases": [
    {
      "database":"oak_feature",
      "connection_string":"postgresql://alice@db.example.com:5432/oak_feature?sslmode=prefer",
      "username":"alice",
      "password":"独立的数据库强密码",
      "schema_version":1
    },
    {
      "database":"oak_projects",
      "connection_string":"postgresql://alice@db.example.com:5432/oak_projects?sslmode=prefer",
      "username":"alice",
      "password":"独立的数据库强密码",
      "schema_version":1
    }
  ]
}
```

`connection_string` 不含密码；客户端使用 `password` 直连。客户端必须校验用户名、数据库路径、无内嵌密码的 PostgreSQL URI 和正整数版本，并拒绝重复数据库名。

错误：`400` 请求错误，`401` 管理密码错误，`403` 禁用、无权限、版本未就绪或代理身份不一致，`429` 限速，`503` 未初始化。

## 当前用户

以下接口需要登录，非 GET 接口需要 CSRF。

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/v1/me/databases` | 返回可访问的 `databases`，包括待迁移库 |
| `GET` | `/v1/me/database-credentials` | 返回 `username` 和数据库 `password` |
| `POST` | `/v1/me/database-credentials/regenerate` | 重建数据库强密码，返回新凭据并断开旧 PG 会话 |
| `PUT` | `/v1/me/password` | 修改管理密码，请求见下文 |

```json
{"old_password":"当前管理密码","new_password":"新管理密码"}
```

## 管理员：用户

全部需要 `is_admin=true`。

### `GET /v1/admin/users`

返回 `{"users":[...]}`。

### `POST /v1/admin/users`

```json
{"username":"alice","password":"可选管理密码","is_admin":false,"groups":["Editors"]}
```

`password` 为空时生成一次性管理密码。返回 `user` 和 `temporary_password`。数据库密码另行随机生成，不在此响应中泄露。

### `PATCH /v1/admin/users/{username}`

只传需要修改的字段：

```json
{"is_admin":false,"disabled":false,"groups":["Editors"]}
```

禁用立即撤销 LOGIN、断开 PG 会话并删除控制面会话。最后一个启用中的管理员不能降级或禁用。

### `DELETE /v1/admin/users/{username}`

删除账号、授权和同名 PG 角色，保留项目数据。不能删除当前登录账号或最后一个启用中的管理员。

### `POST /v1/admin/users/{username}/password`

请求 `{"password":"可选新管理密码"}`。留空生成临时密码，响应 `temporary_password`。只重置管理密码，数据库密码不变；该用户的现有控制面会话被删除。

## 管理员：用户组

- `GET /v1/admin/groups`：返回组及成员。
- `POST /v1/admin/groups`：请求 `{"name":"Editors"}`。
- `DELETE /v1/admin/groups/{name}`：删除组并同步收回该组继承的权限。

组名 2-48 个 Unicode 字母/数字字符，可含空格、点、横线和下划线，以字母开头。

## 管理员：数据库和迁移

### `GET /v1/admin/databases`

返回数据库数组和 `latest_schema_version`。每个数据库含 `name`、`migrated`、`schema_version`、`created_at`、`migrated_at`。

### `POST /v1/admin/databases`

请求 `{"name":"oak_feature"}`。创建数据库、执行最新 Quercus 迁移并同步授权。

### `POST /v1/admin/databases/{name}/migrate`

幂等执行向前迁移，返回 `{"schema_version":1}`。高于服务支持版本的库会被拒绝。

### `POST /v1/admin/sync`

重新计算全部 PG 角色成员关系。用于从部分失败或人工改动中恢复。

## 管理员：数据库授权

### `GET /v1/admin/databases/{name}/grants`

```json
{"users":["alice"],"groups":["Editors"]}
```

### `PUT /v1/admin/databases/{name}/grants`

以上述完整数组替换授权，并同步 PG 角色成员关系。用户有效权限为直接授权和所有用户组授权的并集；管理员隐式拥有全部项目库权限。

## 状态码

- `400`：JSON、字段或输入校验失败。
- `401`：未登录或本地管理密码错误。
- `403`：CSRF、权限、禁用、受信代理校验失败。
- `404`：记录或路由不存在。
- `409`：重名、重复初始化、最后管理员保护等状态冲突。
- `429`：登录或连接尝试过于频繁。
- `500`：控制面操作失败，详细原因仅写服务日志。
- `503`：PostgreSQL/OIDC 不可用或控制面未初始化。

---

# Oak Control Plane API (English)

The base path is `/api`. Except for setup status, authentication methods, OIDC and `/v2/connect`, management endpoints require an HttpOnly session cookie. Every response is JSON, with errors shaped as `{"error":"description"}`.

## General conventions

- Sessions last 12 hours. The cookie is `oak_session` with SameSite=Strict; Secure is required for HTTPS.
- Call `GET /v1/session` first to obtain `csrf_token`, then send `X-CSRF-Token` on every non-GET session request.
- `/v2/connect` uses neither session cookies nor CSRF, but is rate limited.
- Passwords, database credentials and temporary passwords are returned with `Cache-Control: no-store`.
- Management passwords contain 8–128 characters and cannot contain the username. Database passwords are generated by the service and cannot be customized.
- Ordinary usernames match `^[a-z][a-z0-9_]{2,31}$`; database names match `^[a-z][a-z0-9_]{0,62}$`.

## Setup and health

### `GET /v1/setup/status`

Returns `configured`, `initialized` and `latest_schema_version`.

### `POST /v1/setup`

```json
{
  "setup_token":"one-time token from the terminal",
  "pg_host":"127.0.0.1",
  "pg_port":5432,
  "pg_admin_user":"postgres",
  "pg_admin_password":"PostgreSQL administrator password",
  "auth_database":"postgres",
  "public_host":"db.example.com",
  "public_port":5432,
  "sslmode":"prefer",
  "pg_sslrootcert":"/var/lib/oak/tls/ca.crt",
  "pg_sslcert":"",
  "pg_sslkey":"",
  "public_sslrootcert":"/etc/oak/tls/ca.crt",
  "public_sslcert":"",
  "public_sslkey":"",
  "initial_database":"oak_projects",
  "admin_username":"admin",
  "admin_password":"management password"
}
```

Creates the control database, initial project database, Quercus schema version 1 and the first administrator, and returns an administrator session. It can succeed only once.

`pg_sslrootcert`, `pg_sslcert` and `pg_sslkey` are TLS paths inside the control-plane container. `public_sslrootcert`, `public_sslcert` and `public_sslkey` are paths on the Oak client machine and are returned in the connection string. Client certificates and private keys must be configured in pairs; leave them empty for CA-only verification.

### `GET /v1/health`

Success: `200 {"status":"ok","schema_version":1}`. Returns `503` when unconfigured or when PostgreSQL is unavailable.

## Authentication

### `GET /v1/auth/methods`

Returns the booleans `local`, `oidc` and `header`.

### `GET /v1/session`

Creates or reads a session:

```json
{"user":null,"csrf_token":"...","expires_at":"2026-12-23T12:00:00Z"}
```

For an authenticated session, `user` contains `username`, `is_admin`, `disabled`, `groups` and `created_at`.

### `POST /v1/session/login`

Requires the pre-login CSRF token. Request `{"username":"alice","password":"management password"}`. Success returns the user and a new `csrf_token`, and rotates the session cookie.

### `POST /v1/session/header`

Requires the pre-login CSRF token and an identity header from a trusted proxy. No JSON body. Creates or signs in the matching account and returns a session.

### OIDC

- `GET /v1/auth/oidc/start`: creates a single-use state, PKCE verifier and nonce, then redirects to the identity provider.
- `GET /v1/auth/oidc/callback?code=...&state=...`: exchanges and validates the token, creates a session and redirects to `/account`.

### `POST /v1/session/logout`

Requires CSRF. Deletes the current session and clears the cookie.

## Oak multi-database connection

### `POST /v2/connect`

Local-password request:

```json
{"username":"alice","password":"management password","database":"optional database name"}
```

A trusted proxy may omit the password and send `X-Oak-User: alice`. When `database` is empty, every authorized project database with a compatible schema version is returned.

`200`:

```json
{
  "databases": [
    {
      "database":"oak_feature",
      "connection_string":"postgresql://alice@db.example.com:5432/oak_feature?sslmode=prefer",
      "username":"alice",
      "password":"independent strong database password",
      "schema_version":1
    },
    {
      "database":"oak_projects",
      "connection_string":"postgresql://alice@db.example.com:5432/oak_projects?sslmode=prefer",
      "username":"alice",
      "password":"independent strong database password",
      "schema_version":1
    }
  ]
}
```

`connection_string` has no embedded password; clients use `password` for the direct connection. Clients must validate the username, database path, password-free PostgreSQL URI and positive schema version, and reject duplicate database names.

Errors: `400` invalid request, `401` invalid management password, `403` disabled account, missing grant, incompatible schema or proxy identity mismatch, `429` rate limited, `503` uninitialized.

## Current user

These endpoints require a session; non-GET requests require CSRF.

| Method | Path | Description |
|---|---|---|
| `GET` | `/v1/me/databases` | Returns accessible `databases`, including databases awaiting migration |
| `GET` | `/v1/me/database-credentials` | Returns database `username` and `password` |
| `POST` | `/v1/me/database-credentials/regenerate` | Generates a new strong database password, returns it and disconnects old PG sessions |
| `PUT` | `/v1/me/password` | Changes the management password; body shown below |

```json
{"old_password":"current management password","new_password":"new management password"}
```

## Administrator: users

All endpoints require `is_admin=true`.

### `GET /v1/admin/users`

Returns `{"users":[...]}`.

### `POST /v1/admin/users`

```json
{"username":"alice","password":"optional management password","is_admin":false,"groups":["Editors"]}
```

An empty `password` creates a one-time management password. The response contains `user` and `temporary_password`. A separate random database password is created but is not exposed in this response.

### `PATCH /v1/admin/users/{username}`

Send only fields to change:

```json
{"is_admin":false,"disabled":false,"groups":["Editors"]}
```

Disabling immediately revokes LOGIN, disconnects PG sessions and deletes control-plane sessions. The last enabled administrator cannot be demoted or disabled.

### `DELETE /v1/admin/users/{username}`

Deletes the account, grants and same-named PG role while preserving project data. The current account and the last enabled administrator cannot be deleted.

### `POST /v1/admin/users/{username}/password`

Body: `{"password":"optional new management password"}`. An empty value generates a temporary password and returns `temporary_password`. Only the management password is reset; the database password is unchanged. Existing control-plane sessions for that user are deleted.

## Administrator: groups

- `GET /v1/admin/groups`: lists groups and members.
- `POST /v1/admin/groups`: body `{"name":"Editors"}`.
- `DELETE /v1/admin/groups/{name}`: deletes a group and revokes access inherited through it.

Group names contain 2–48 Unicode letters/numbers, spaces, dots, hyphens or underscores, and start with a letter.

## Administrator: databases and migrations

### `GET /v1/admin/databases`

Returns the database array and `latest_schema_version`. Each item includes `name`, `migrated`, `schema_version`, `created_at` and `migrated_at`.

### `POST /v1/admin/databases`

Body `{"name":"oak_feature"}`. Creates the database, runs the latest Quercus migration and synchronizes grants.

### `POST /v1/admin/databases/{name}/migrate`

Idempotently applies forward migrations and returns `{"schema_version":1}`. A database newer than the supported version is rejected.

### `POST /v1/admin/sync`

Recomputes every PG role membership. Use it to recover from partial failures or manual changes.

## Administrator: database grants

### `GET /v1/admin/databases/{name}/grants`

```json
{"users":["alice"],"groups":["Editors"]}
```

### `PUT /v1/admin/databases/{name}/grants`

Replaces grants with the complete arrays and synchronizes PG role membership. A user's effective access is the union of direct grants and every group grant. Administrators implicitly have access to every project database.

## Status codes

- `400`: invalid JSON, fields or input.
- `401`: unauthenticated or invalid local management password.
- `403`: CSRF, authorization, disabled-account or trusted-proxy failure.
- `404`: missing record or route.
- `409`: duplicate name, repeated setup, last-administrator protection and other state conflicts.
- `429`: too many login or connection attempts.
- `500`: control-plane operation failed; details are written only to service logs.
- `503`: PostgreSQL/OIDC unavailable or control plane not initialized.
