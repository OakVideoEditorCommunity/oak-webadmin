# Oak WebAdmin

[English](README.md)

Oak/Quercus 的 PostgreSQL 控制面。Go 后端内嵌 Vue 3 SPA，集中管理项目数据库、真实 PostgreSQL 角色、用户组和访问授权，并向 Oak 客户端返回多数据库连接信息和独立的数据库强密码。

## 功能

- 界面支持简体中文、英语、日语、德语、法语、西班牙语、葡萄牙语和俄语。首次访问时跟随浏览器语言，未匹配时使用英语。通过 `Language` 切换后，当前浏览器会记住选择。
- 初始化向导：配置 PostgreSQL、创建 `oak_control` 管理库和首个项目库、创建管理员。
- 用户管理：创建、查询、编辑、禁用、删除、重置管理密码、分配用户组、授予管理员权限；最后一个启用中的管理员不能删除、禁用或降级。
- 双密码：管理密码使用 Argon2id 哈希；数据库密码为 128 位随机值，使用本机 `master.key` 经 AES-256-GCM 加密保存。用户可查看或重新生成自己的数据库密码。
- 数据库与用户组：每个账号对应同名 PostgreSQL LOGIN 角色；可按用户或用户组授权，有效权限取并集，管理员可访问全部项目库。
- 版本化迁移：版本 1 对应 Quercus 官方 `projects`、`project_leases`、`settings`、`snapshots`、`journal` 五张表。迁移只由控制面执行，Oak/Quercus 只读校验并在不兼容时停止连接。
- 最小权限：普通角色只能读写五张业务表及项目 ID 序列，不能读取迁移版本表、建表、改表或连接管理库。
- 认证：本地管理密码、OIDC 授权码 + PKCE、受信代理请求头代认证。
- 安全：HttpOnly 会话、CSRF、防重放 OIDC state/nonce、登录限速、严格响应校验、无明文数据库密码连接串。

## 技术栈

- Go 1.27、`net/http`、`pgx`
- PostgreSQL 15+
- Vue 3、Vue Router、Vite、pnpm
- 纯 Go 构建，不需要 CGO 或 SQLite

## 本地开发

```bash
go test ./...
go vet ./...
pnpm install
pnpm dev
```

另一个终端启动后端：

```bash
go run ./cmd/oak-webadmin --data ./data --host 127.0.0.1 --port 8632
```

打开 `http://127.0.0.1:5173`。Vite 将 `/api` 代理到 8632。终端会打印一次性初始化口令，口令 24 小时内有效。

## 生产构建

[下载 v0.1.1 单文件程序](https://github.com/OakVideoEditorCommunity/oak-webadmin/releases/tag/v0.1.1) 或参阅[裸机与 Docker 部署指南](docs/DEPLOYMENT.md)。从源码构建请运行以下命令。

```bash
pnpm install --frozen-lockfile
pnpm build
CGO_ENABLED=0 go build -trimpath -o oak-webadmin ./cmd/oak-webadmin
./oak-webadmin --data /var/lib/oak --host 127.0.0.1 --port 8632
```

`pnpm build` 将 SPA 写入 `internal/httpapi/dist`，Go 编译时通过 `embed.FS` 嵌入，因此最终只需一个二进制文件。

首次打开始终使用 `/setup`。配置写入 `<数据目录>/config.json`（0600），数据库密码加密密钥为 `<数据目录>/master.key`（0600）。请同时备份这两个文件和控制库；丢失 `master.key` 后需要重新生成所有数据库密码。

## Docker Compose

镜像地址：`ghcr.io/oakvideoeditorcommunity/oak-webadmin:0.1.1`。

```bash
export POSTGRES_PASSWORD='替换为强随机的 PostgreSQL 管理密码'
export OAK_PUBLIC_HOST='db.example.com'
docker compose up -d
```

打开 `http://服务器地址:8632/setup`。完整环境变量、HTTPS、OIDC、请求头代理和升级说明见 [部署指南](docs/DEPLOYMENT.md)。

## Oak 客户端接口

```http
POST /api/v2/connect
Content-Type: application/json

{"username":"alice","password":"管理密码"}
```

响应包含 `databases` 数组。每项都有 `database`、`connection_string`、`username`、`password` 和 `schema_version`；连接串本身不含密码，Oak 使用独立的 `password` 建立 PostgreSQL 直连。多个数据库由用户在 Oak 中选择。

已配置受信请求头代认证时，代理也可发送身份头并省略管理密码：

```http
POST /api/v2/connect
X-Oak-User: alice
Content-Type: application/json

{}
```

完整接口、字段和错误码见 [API 文档](docs/API.md)。

## 配置

环境变量优先于 `config.json`。常用配置：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `OAK_DATA_DIR` | `./data` | 配置与密钥目录 |
| `OAK_PG_HOST` / `OAK_PG_PORT` | `127.0.0.1` / `5432` | PostgreSQL 管理连接 |
| `OAK_PG_ADMIN_USER` / `OAK_PG_ADMIN_PASSWORD` | `postgres` / 空 | 需 CREATEDB、CREATEROLE 的管理账号 |
| `OAK_CONTROL_DATABASE` | `oak_control` | 独立控制库 |
| `OAK_AUTH_DATABASE` | `postgres` | 管理连接使用的维护库 |
| `OAK_PUBLIC_HOST` / `OAK_PUBLIC_PORT` | 同 PG 地址 | 下发给 Oak 的直连地址 |
| `OAK_SSLMODE` | `prefer` | `disable`、`prefer`、`require`、`verify-ca`、`verify-full` |
| `OAK_PG_SSLROOTCERT` | 空 | 控制面 CA 根证书路径 |
| `OAK_PG_SSLCERT` / `OAK_PG_SSLKEY` | 空 | 控制面客户端证书和私钥，必须成对配置 |
| `OAK_PUBLIC_SSLROOTCERT` | 空 | 下发给 Oak 的客户端 CA 路径 |
| `OAK_PUBLIC_SSLCERT` / `OAK_PUBLIC_SSLKEY` | 空 | 下发给 Oak 的客户端证书和私钥，必须成对配置 |
| `OAK_LISTEN_HOST` / `OAK_LISTEN_PORT` | `127.0.0.1` / `8632` | HTTP 监听 |
| `OAK_SECURE_COOKIES` | `false` | HTTPS 部署必须为 `true` |

OIDC 和请求头认证配置见部署指南。

## 发布

`.github/workflows/publish.yml` 运行测试并构建 `linux/amd64`、`linux/arm64` 镜像，推送 GHCR。发布标签 `vX.Y.Z` 同时生成 semver 镜像标签。

## 许可证与贡献

代码以 **GNU General Public License v3.0 or later** 发布，见 [LICENSE](LICENSE)。贡献者需要同意 Oak 的 [贡献者许可协议](CLA.md)。
