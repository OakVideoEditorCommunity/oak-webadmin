FROM node:22-alpine AS frontend
WORKDIR /src
RUN corepack enable && corepack prepare pnpm@10.0.0 --activate
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY index.html vite.config.js ./
COPY src ./src
RUN pnpm build

FROM golang:1.27-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=frontend /src/internal/httpapi/dist ./internal/httpapi/dist
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/oak-webadmin ./cmd/oak-webadmin

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget && addgroup -g 10001 oak && adduser -D -u 10001 -G oak oak
WORKDIR /app
COPY --from=backend /out/oak-webadmin /usr/local/bin/oak-webadmin
RUN mkdir -p /var/lib/oak && chown -R oak:oak /var/lib/oak
USER oak
ENV OAK_DATA_DIR=/var/lib/oak OAK_LISTEN_HOST=0.0.0.0 OAK_LISTEN_PORT=8632
VOLUME ["/var/lib/oak"]
EXPOSE 8632
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:8632/ || exit 1
ENTRYPOINT ["/usr/local/bin/oak-webadmin"]
