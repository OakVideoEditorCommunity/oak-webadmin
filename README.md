# Oak WebAdmin

[简体中文](README.zh-CN.md)

Oak WebAdmin manages shared PostgreSQL project libraries for Oak and Quercus. Administrators can create databases, manage PostgreSQL roles and groups, and grant access through a web interface. Editors sign in from Oak and select a library without entering a connection string.

The Go server embeds the Vue 3 interface in a single executable.

## Features

- The interface supports Simplified Chinese, English, Japanese, German, French, Spanish, Portuguese and Russian. It follows browser preferences on first visit and falls back to English. Use `Language` to save a preference in this browser.
- Setup wizard: configure PostgreSQL, create the `oak_control` management database and first project database, and create the initial administrator.
- User management: create, query, edit, disable and delete users, reset management passwords, assign groups and grant administrator privileges. The last enabled administrator cannot be deleted, disabled or demoted.
- Two independent passwords: management passwords use Argon2id hashes. Database passwords contain 128 bits of randomness and are encrypted with AES-256-GCM using the local `master.key`. Users can view and regenerate their own database password.
- Databases and groups: every account has a same-named PostgreSQL LOGIN role. Access can be granted to users or groups; effective access is the union, while administrators can access every project database.
- Versioned migrations: version 1 contains the official Quercus `projects`, `project_leases`, `settings`, `snapshots` and `journal` tables. Only the control plane runs migrations. Oak/Quercus validates read-only and stops when the schema is incompatible.
- Least privilege: ordinary roles can read and write only the five project tables and the project ID sequence. They cannot read the migration table, create or alter tables, or connect to the control database.
- Authentication: local management passwords, OIDC authorization code flow with PKCE, and trusted reverse-proxy header authentication.
- Security: HttpOnly sessions, CSRF protection, OIDC state/nonce replay protection, login rate limits, strict response validation and no plaintext database passwords in connection strings.

## Technology stack

- Go 1.27, `net/http`, `pgx`
- PostgreSQL 15+
- Vue 3, Vue Router, Vite, pnpm
- Pure Go build with no CGO or SQLite

## Local development

```bash
go test ./...
go vet ./...
pnpm install
pnpm dev
```

Start the backend in another terminal:

```bash
go run ./cmd/oak-webadmin --data ./data --host 127.0.0.1 --port 8632
```

Open `http://127.0.0.1:5173`. Vite proxies `/api` to port 8632. The terminal prints a one-time setup token, valid for 24 hours.

## Production build

[Download standalone binaries](https://github.com/OakVideoEditorCommunity/oak-webadmin/releases/tag/v0.1.1) or read the [bare-metal and Docker guide](docs/DEPLOYMENT.md#deployment-guide-english). To build from source, run the following commands.

```bash
pnpm install --frozen-lockfile
pnpm build
CGO_ENABLED=0 go build -trimpath -o oak-webadmin ./cmd/oak-webadmin
./oak-webadmin --data /var/lib/oak --host 127.0.0.1 --port 8632
```

`pnpm build` writes the SPA to `internal/httpapi/dist`, and Go embeds it with `embed.FS`, producing a single binary.

The first launch always uses `/setup`. Configuration is written to `<data-dir>/config.json` (0600), and database passwords are encrypted with `<data-dir>/master.key` (0600). Back up both files and the control database. If `master.key` is lost, every database password must be regenerated.

## Docker Compose

Image: `ghcr.io/oakvideoeditorcommunity/oak-webadmin:0.1.1`.

```bash
export POSTGRES_PASSWORD='replace-with-a-strong-random-postgresql-password'
export OAK_PUBLIC_HOST='db.example.com'
docker compose up -d
```

Open `http://server-address:8632/setup`. See the [deployment guide](docs/DEPLOYMENT.md#deployment-guide-english) for environment variables, HTTPS, OIDC, trusted-proxy authentication and upgrades.

## Oak client API

```http
POST /api/v2/connect
Content-Type: application/json

{"username":"alice","password":"management password"}
```

The response contains a `databases` array. Each item includes `database`, `connection_string`, `username`, `password` and `schema_version`. The connection string itself has no password; Oak uses the independent `password` for the direct PostgreSQL connection. Users choose among multiple databases in Oak.

With trusted-header authentication enabled, a proxy can supply the identity header and omit the management password:

```http
POST /api/v2/connect
X-Oak-User: alice
Content-Type: application/json

{}
```

See the [API documentation](docs/API.md#oak-control-plane-api-english) for every endpoint, field and error code.

## Configuration

Environment variables override `config.json`. Common settings:

| Variable | Default | Description |
|---|---|---|
| `OAK_DATA_DIR` | `./data` | Configuration and key directory |
| `OAK_PG_HOST` / `OAK_PG_PORT` | `127.0.0.1` / `5432` | PostgreSQL management connection |
| `OAK_PG_ADMIN_USER` / `OAK_PG_ADMIN_PASSWORD` | `postgres` / empty | Management account requiring CREATEDB and CREATEROLE |
| `OAK_CONTROL_DATABASE` | `oak_control` | Dedicated control database |
| `OAK_AUTH_DATABASE` | `postgres` | Maintenance database for management connections |
| `OAK_PUBLIC_HOST` / `OAK_PUBLIC_PORT` | Same as PG | Address returned to Oak clients |
| `OAK_SSLMODE` | `prefer` | `disable`, `prefer`, `require`, `verify-ca`, `verify-full` |
| `OAK_PG_SSLROOTCERT` | Empty | Control-plane CA root certificate path |
| `OAK_PG_SSLCERT` / `OAK_PG_SSLKEY` | Empty | Control-plane client certificate and key, configured together |
| `OAK_PUBLIC_SSLROOTCERT` | Empty | Client CA path returned to Oak |
| `OAK_PUBLIC_SSLCERT` / `OAK_PUBLIC_SSLKEY` | Empty | Client certificate and key returned to Oak, configured together |
| `OAK_LISTEN_HOST` / `OAK_LISTEN_PORT` | `127.0.0.1` / `8632` | HTTP listener |
| `OAK_SECURE_COOKIES` | `false` | Must be `true` for HTTPS deployments |

See the deployment guide for OIDC and trusted-header authentication settings.

## Publishing

`.github/workflows/publish.yml` runs tests and publishes `linux/amd64` and `linux/arm64` images to GHCR. A `vX.Y.Z` tag also creates semver image tags.

## License and contributing

The code is released under **GNU General Public License v3.0 or later**; see [LICENSE](LICENSE). Contributors must accept Oak's [Contributor License Agreement](CLA.md).
