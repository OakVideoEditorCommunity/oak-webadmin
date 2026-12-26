# 部署指南

## 1. 架构与端口

控制面使用一个 PostgreSQL 集群中的两种数据库：

- `oak_control`：用户、密码哈希、加密后的数据库凭据、用户组、授权、会话和 OIDC 状态。启动时自动创建或升级控制表；普通项目角色没有连接权限。
- 项目库：Quercus 五张业务表和 `oak_schema_migrations` 版本表。只有初始化向导或管理员显式迁移会修改项目库结构。

Oak 客户端需要同时访问：

- 控制面 HTTP(S)，默认 `8632`，用于登录和获取项目库列表。
- PostgreSQL，默认 `5432`，用于实际项目读写。

## 2. Docker Compose 部署

在 Linux AMD64 或 ARM64 主机安装 Docker Engine 和 Compose 插件。在独立目录中下载版本固定的配置。Compose 默认启动 WebAdmin 0.1.1 和 PostgreSQL 17，使用 `oak-data` 和 `postgres-data` 两个持久卷。使用已有 PostgreSQL 的裸机部署见第 3 节。

```bash
base=https://github.com/OakVideoEditorCommunity/oak-webadmin/releases/download/v0.1.1
curl -fLO "$base/compose.yaml"
curl -fLO "$base/SHA256SUMS"
grep '  compose.yaml$' SHA256SUMS | sha256sum -c - || exit 1
test -e .env || (umask 077; printf 'POSTGRES_PASSWORD=%s\nOAK_PUBLIC_HOST=db.example.com\n' "$(openssl rand -hex 32)" >.env)
```

编辑 `.env`，将 `db.example.com` 改为剪辑工作站能访问的数据库主机名或 IP。可用 `OAK_HTTP_PORT` 和 `OAK_PUBLIC_PORT` 修改默认端口 8632 和 5432。保留首次生成的密码，已有数据卷不会因更改变量而重置密码。将两个端口限制在可信网络内。

```bash
docker compose pull
docker compose up -d
docker compose ps
docker compose logs web
```

在可信内网打开 `http://<服务器地址>:8632/setup`，使用日志中的一次性口令。向导中数据库主机填 `postgres`，内部端口填 `5432`，账号填 `postgres`，密码取自 `.env`。客户端地址填实际对外地址和端口。创建首个库和管理员后检查 `/api/v1/health`。备份两个卷和 `.env`，升级时请保留卷。启用 HTTPS 后设置 `OAK_SECURE_COOKIES=true`。需要挂载证书时，另行下载同版 `compose.tls.yaml`。

## 3. Linux 裸机部署

准备 PostgreSQL 15 或更新版本，以及能创建数据库和角色的管理账号。下载对应架构的单文件程序，内含 Vue 页面。运行时只需数据库和该文件，无需安装 Go、Node.js 或单独部署静态目录。以下步骤适用于首次安装。

```bash
base=https://github.com/OakVideoEditorCommunity/oak-webadmin/releases/download/v0.1.1
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) exit 1 ;;
esac
bin=oak-webadmin-linux-$arch
curl -fLO "$base/$bin"
curl -fLO "$base/SHA256SUMS"
grep "  $bin$" SHA256SUMS | sha256sum -c - || exit 1
sudo install -m 0755 "$bin" /usr/local/bin/oak-webadmin
sudo useradd --system --home-dir /var/lib/oak --shell /usr/sbin/nologin oak-webadmin
sudo install -d -m 0700 -o oak-webadmin -g oak-webadmin /var/lib/oak
```

将以下内容保存为 `/etc/systemd/system/oak-webadmin.service`，然后运行下方命令。

```ini
[Unit]
Description=Oak WebAdmin
After=network-online.target

[Service]
User=oak-webadmin
ExecStart=/usr/local/bin/oak-webadmin --data /var/lib/oak --host 127.0.0.1 --port 8632
Restart=on-failure
UMask=0077

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now oak-webadmin
sudo journalctl -u oak-webadmin -n 20
curl -fsS http://127.0.0.1:8632/api/v1/setup/status
```

通过本机浏览器或 SSH 端口转发打开 `http://127.0.0.1:8632/setup`，输入日志中的一次性口令和现有数据库管理凭据。数据库连接地址从服务端视角填写，客户端地址从剪辑工作站视角填写。使用反向代理向团队提供 HTTPS 入口。初始化前 `/api/v1/health` 返回 503，初始化后应返回 200。升级时先备份数据库和 `/var/lib/oak`，保留 `config.json` 与 `master.key`，替换程序后重启服务。

## 4. PostgreSQL TLS 与证书挂载

仓库提供 `compose.tls.yaml`，将宿主机证书目录只读挂载到控制面容器。准备证书：

```bash
mkdir -p tls
cp /path/to/ca.crt tls/ca.crt
# 双向 TLS 时才需要客户端证书和私钥：
cp /path/to/client.crt tls/client.crt
cp /path/to/client.key tls/client.key
sudo chown -R 10001:10001 tls
chmod 700 tls
chmod 600 tls/*
```

启动时叠加 TLS 配置：

```bash
export OAK_TLS_DIR="$PWD/tls"
docker compose -f compose.yaml -f compose.tls.yaml up -d
```

默认使用 `verify-full` 和容器内的 `/var/lib/oak/tls/ca.crt`。可通过 `OAK_SSLMODE`、`OAK_PG_SSLROOTCERT` 修改。双向 TLS 还需设置：

```bash
export OAK_PG_SSLCERT=/var/lib/oak/tls/client.crt
export OAK_PG_SSLKEY=/var/lib/oak/tls/client.key
```

仅 CA 校验时，客户端证书和私钥保持为空。证书和私钥必须成对配置；私钥必须能被容器内 UID `10001` 读取，且不能向其他用户开放写权限。

初始化向导也提供相同配置。`Oak 客户端 TLS 文件` 是**客户端机器上的路径**，与控制面容器路径不同。它们会作为 `sslrootcert`、`sslcert`、`sslkey` 参数写入连接串，供 Oak 原生 PostgreSQL 连接使用。对应环境变量为 `OAK_PUBLIC_SSLROOTCERT`、`OAK_PUBLIC_SSLCERT`、`OAK_PUBLIC_SSLKEY`。

生产环境建议使用 HTTPS，并设置：

```bash
export OAK_SECURE_COOKIES=true
```

Nginx 示例：

```nginx
server {
    listen 443 ssl http2;
    server_name oak-admin.example.com;
    # ssl_certificate /etc/nginx/tls/fullchain.pem;
    # ssl_certificate_key /etc/nginx/tls/private.key;

    location / {
        proxy_pass http://127.0.0.1:8632;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        # 防止客户端伪造代理身份；未启用请求头认证时也建议清除。
        proxy_set_header X-Oak-User "";
    }
}
```

`OAK_PUBLIC_HOST` 是 PostgreSQL 地址，不一定与控制面域名相同。PostgreSQL 的 TLS 由 `OAK_SSLMODE` 控制，需要证书校验时使用 `verify-full` 并正确配置客户端 CA。

## 5. OIDC 统一身份认证

支持标准 OpenID Connect Discovery、授权码流程和 PKCE S256。控制面验证签名、issuer、audience、有效期和 nonce，state 只能消费一次。

| 环境变量 | 说明 |
|---|---|
| `OAK_OIDC_ISSUER` | issuer，例如 `https://id.example.com/realms/oak` |
| `OAK_OIDC_CLIENT_ID` | 客户端 ID |
| `OAK_OIDC_CLIENT_SECRET` | 客户端密钥；公共客户端可留空 |
| `OAK_OIDC_REDIRECT_URL` | 建议显式设置为 `https://oak-admin.example.com/api/v1/auth/oidc/callback` |
| `OAK_OIDC_USERNAME_CLAIM` | 用户名声明，默认 `preferred_username` |
| `OAK_OIDC_AUTO_PROVISION` | `true` 时自动创建普通用户，默认 `false` |

在 OIDC 服务端登记完全一致的回调 URL。用户名必须匹配 `^[a-z][a-z0-9_]{2,31}$`。自动创建的账号不是管理员、不属于任何用户组，需管理员后续授权。已有管理员也可通过 OIDC 登录，其管理员身份由控制面记录决定，OIDC 声明不会提升权限。

## 6. 请求头代认证

仅当明确启用并配置受信代理时有效：

| 环境变量 | 说明 |
|---|---|
| `OAK_HEADER_AUTH_ENABLED` | 设为 `true` |
| `OAK_HEADER_AUTH_NAME` | 身份头，默认 `X-Oak-User` |
| `OAK_TRUSTED_PROXIES` | 逗号分隔的代理 IP/CIDR，例如 `127.0.0.1,10.20.0.0/16` |
| `OAK_HEADER_AUTO_PROVISION` | 自动创建普通用户，默认 `false` |

来源地址由直接 TCP 对端确定，`X-Forwarded-For` 不参与信任判断。代理必须覆盖或清除外部传入的身份头：

```nginx
location / {
    proxy_pass http://127.0.0.1:8632;
    proxy_set_header X-Oak-User $remote_user;
}
```

控制面不应绕过代理直接暴露给不可信客户端。受信代理向 `/api/v2/connect` 发送身份头时可省略管理密码；请求中的 `username` 若存在，必须与身份头一致。

## 7. 迁移和升级

1. 备份 PostgreSQL 和 `oak-data`。
2. 拉取新镜像并启动。
3. 控制库结构由服务自动执行向前迁移。
4. 管理员进入“数据库”，检查 `schema_version`，逐个点击“执行迁移”。
5. 再升级 Oak 客户端。

项目库迁移版本按顺序执行并记录到 `oak_schema_migrations`。Oak/Quercus 永远不会自动修复 PostgreSQL；结构缺失或 incompatible 时会提示联系管理员并退出连接。升级前不要手工修改版本号。

## 8. GHCR 发布

GitHub Actions 在 `main` 和 `v*` 标签上运行测试并构建多架构镜像。镜像命名空间固定为：

```text
ghcr.io/oakvideoeditorcommunity/oak-webadmin
```

工作流使用仓库的 `GITHUB_TOKEN`，需要仓库设置允许 Actions 写 packages。首次发布后，将 GHCR package 可见性设为 Public，并在 package 设置中关联仓库，便于公开拉取和显示源码。

---

# Deployment Guide (English)

## 1. Architecture and ports

The control plane uses two kinds of databases in one PostgreSQL cluster:

- `oak_control`: users, password hashes, encrypted database credentials, groups, grants, sessions and OIDC state. Control tables are created or upgraded at startup; ordinary project roles cannot connect to this database.
- Project databases: the five Quercus project tables and the `oak_schema_migrations` version table. Only the setup wizard or an administrator explicitly running a migration can change a project schema.

Oak clients need access to both:

- The control plane over HTTP(S), default `8632`, for authentication and database discovery.
- PostgreSQL, default `5432`, for actual project reads and writes.

## 2. Docker Compose deployment

Install Docker Engine and the Compose plugin on Linux AMD64 or ARM64. In a dedicated directory, fetch the pinned configuration. It runs WebAdmin 0.1.1 and PostgreSQL 17 with persistent volumes named `oak-data` and `postgres-data`. For an existing PostgreSQL server, see section 3.

```bash
base=https://github.com/OakVideoEditorCommunity/oak-webadmin/releases/download/v0.1.1
curl -fLO "$base/compose.yaml"
curl -fLO "$base/SHA256SUMS"
grep '  compose.yaml$' SHA256SUMS | sha256sum -c - || exit 1
test -e .env || (umask 077; printf 'POSTGRES_PASSWORD=%s\nOAK_PUBLIC_HOST=db.example.com\n' "$(openssl rand -hex 32)" >.env)
```

Edit `.env` and replace `db.example.com` with the database host reachable by editor workstations. Override ports 8632 and 5432 with `OAK_HTTP_PORT` and `OAK_PUBLIC_PORT` if needed. Keep the original password. Changing the variable does not reset an existing database volume. Restrict both ports to trusted networks.

```bash
docker compose pull
docker compose up -d
docker compose ps
docker compose logs web
```

On a trusted LAN, open `http://<server>:8632/setup` with the one-time token from the logs. Use host `postgres`, internal port `5432`, user `postgres` and the password from `.env`. Enter the external host and port for clients. Create the first library and administrator, then check `/api/v1/health`. Back up both volumes and `.env`. Preserve the volumes during upgrades. Enable `OAK_SECURE_COOKIES=true` with HTTPS. For certificate mounts, download `compose.tls.yaml` from the same release.

## 3. Bare-metal Linux deployment

Prepare PostgreSQL 15 or later and an administrator who can create databases and roles. The standalone binary includes the Vue UI. Running it requires no Go, Node.js or separate static file server. For a fresh install, use the following commands.

```bash
base=https://github.com/OakVideoEditorCommunity/oak-webadmin/releases/download/v0.1.1
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) exit 1 ;;
esac
bin=oak-webadmin-linux-$arch
curl -fLO "$base/$bin"
curl -fLO "$base/SHA256SUMS"
grep "  $bin$" SHA256SUMS | sha256sum -c - || exit 1
sudo install -m 0755 "$bin" /usr/local/bin/oak-webadmin
sudo useradd --system --home-dir /var/lib/oak --shell /usr/sbin/nologin oak-webadmin
sudo install -d -m 0700 -o oak-webadmin -g oak-webadmin /var/lib/oak
```

Save this unit as `/etc/systemd/system/oak-webadmin.service` and run the commands below.

```ini
[Unit]
Description=Oak WebAdmin
After=network-online.target

[Service]
User=oak-webadmin
ExecStart=/usr/local/bin/oak-webadmin --data /var/lib/oak --host 127.0.0.1 --port 8632
Restart=on-failure
UMask=0077

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now oak-webadmin
sudo journalctl -u oak-webadmin -n 20
curl -fsS http://127.0.0.1:8632/api/v1/setup/status
```

Open `http://127.0.0.1:8632/setup` locally or via SSH port forwarding. Enter the one-time token from the journal and the existing PostgreSQL credentials. Use the database address reachable from WebAdmin for administration and the address reachable from workstations for clients. Expose WebAdmin to your team through an HTTPS reverse proxy. The health endpoint returns 503 before setup and 200 after setup. Back up PostgreSQL and `/var/lib/oak`, including `config.json` and `master.key`, before replacing the binary and restarting the service.

## 4. PostgreSQL TLS and certificate mounts

The repository provides `compose.tls.yaml`, which mounts a host certificate directory read-only into the control-plane container. Prepare the certificates:

```bash
mkdir -p tls
cp /path/to/ca.crt tls/ca.crt
# Required only for mutual TLS:
cp /path/to/client.crt tls/client.crt
cp /path/to/client.key tls/client.key
sudo chown -R 10001:10001 tls
chmod 700 tls
chmod 600 tls/*
```

Start with both Compose files:

```bash
export OAK_TLS_DIR="$PWD/tls"
docker compose -f compose.yaml -f compose.tls.yaml up -d
```

The default is `verify-full` with `/var/lib/oak/tls/ca.crt` inside the container. Override it with `OAK_SSLMODE` and `OAK_PG_SSLROOTCERT`. Mutual TLS also requires:

```bash
export OAK_PG_SSLCERT=/var/lib/oak/tls/client.crt
export OAK_PG_SSLKEY=/var/lib/oak/tls/client.key
```

For CA-only verification, leave the client certificate and key empty. Certificates and keys must be configured in pairs. The key must be readable by container UID `10001` and must not be writable by other users.

The setup wizard exposes the same settings. **Oak client TLS paths are paths on the client machine**, not paths inside the control-plane container. They are returned as `sslrootcert`, `sslcert` and `sslkey` query parameters for Oak's native PostgreSQL connection. The corresponding environment variables are `OAK_PUBLIC_SSLROOTCERT`, `OAK_PUBLIC_SSLCERT` and `OAK_PUBLIC_SSLKEY`.

For production HTTPS, set:

```bash
export OAK_SECURE_COOKIES=true
```

Example Nginx configuration:

```nginx
server {
    listen 443 ssl http2;
    server_name oak-admin.example.com;
    # ssl_certificate /etc/nginx/tls/fullchain.pem;
    # ssl_certificate_key /etc/nginx/tls/private.key;

    location / {
        proxy_pass http://127.0.0.1:8632;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        # Prevent clients from spoofing the identity header.
        proxy_set_header X-Oak-User "";
    }
}
```

`OAK_PUBLIC_HOST` is the PostgreSQL address and can differ from the control-plane domain. PostgreSQL TLS is controlled by `OAK_SSLMODE`; use `verify-full` and configure the client CA correctly when certificate verification is required.

## 5. OIDC single sign-on

The control plane supports standard OpenID Connect Discovery, authorization code flow and PKCE S256. It validates signatures, issuer, audience, expiration and nonce. State values are single-use.

| Variable | Description |
|---|---|
| `OAK_OIDC_ISSUER` | Issuer, for example `https://id.example.com/realms/oak` |
| `OAK_OIDC_CLIENT_ID` | Client ID |
| `OAK_OIDC_CLIENT_SECRET` | Client secret; may be empty for a public client |
| `OAK_OIDC_REDIRECT_URL` | Recommended explicit value: `https://oak-admin.example.com/api/v1/auth/oidc/callback` |
| `OAK_OIDC_USERNAME_CLAIM` | Username claim, default `preferred_username` |
| `OAK_OIDC_AUTO_PROVISION` | Automatically create ordinary users when `true`; default `false` |

Register the exact callback URL with the identity provider. Usernames must match `^[a-z][a-z0-9_]{2,31}$`. Automatically created accounts are not administrators and belong to no groups, so an administrator must grant access later. Existing administrators can also sign in with OIDC; administrator status comes only from control-plane records and is never elevated by OIDC claims.

## 6. Trusted-header authentication

Enable this only with an explicitly trusted proxy:

| Variable | Description |
|---|---|
| `OAK_HEADER_AUTH_ENABLED` | Set to `true` |
| `OAK_HEADER_AUTH_NAME` | Identity header, default `X-Oak-User` |
| `OAK_TRUSTED_PROXIES` | Comma-separated proxy IPs/CIDRs, for example `127.0.0.1,10.20.0.0/16` |
| `OAK_HEADER_AUTO_PROVISION` | Automatically create ordinary users; default `false` |

Trust is based on the direct TCP peer address. `X-Forwarded-For` is not used for this decision. The proxy must overwrite or strip identity headers received from clients:

```nginx
location / {
    proxy_pass http://127.0.0.1:8632;
    proxy_set_header X-Oak-User $remote_user;
}
```

Do not expose the control plane directly to untrusted clients around the proxy. A trusted proxy may omit the management password when sending the identity header to `/api/v2/connect`; if `username` is present, it must match that identity.

## 7. Migration and upgrades

1. Back up PostgreSQL and `oak-data`.
2. Pull and start the new image.
3. The service automatically applies forward control-database migrations.
4. Open Databases as an administrator, inspect `schema_version`, and run Migrate on each project database.
5. Upgrade Oak clients.

Project migrations run in version order and are recorded in `oak_schema_migrations`. Oak/Quercus never repairs PostgreSQL automatically; an uninitialized or incompatible schema produces a friendly administrator-contact error and the connection stops. Do not edit version numbers manually before upgrading.

## 8. GHCR publishing

GitHub Actions tests and builds multi-architecture images on `main` and `v*` tags. The image namespace is:

```text
ghcr.io/oakvideoeditorcommunity/oak-webadmin
```

The workflow uses the repository's `GITHUB_TOKEN`, so Actions must be allowed to write packages. After the first publication, set the GHCR package visibility to Public and link it to the repository for anonymous pulls and source visibility.
