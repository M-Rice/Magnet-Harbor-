FROM node:24-alpine AS web
WORKDIR /src/web
RUN npm install --global pnpm@11.25.0
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/index.html web/tsconfig.json web/vite.config.ts ./
COPY web/src/ ./src/
RUN pnpm build
COPY scripts/licenses.mjs /src/scripts/
RUN node /src/scripts/licenses.mjs web

FROM golang:1.26.4-alpine AS server
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/cmd/server/ ./cmd/server/
COPY server/internal/ ./internal/
COPY server/web/embed.go ./web/
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o /out/magnet-player ./cmd/server
COPY scripts/licenses.mjs /src/scripts/
RUN apk add --no-cache nodejs && node /src/scripts/licenses.mjs server

FROM alpine:3.24
RUN apk add --no-cache ca-certificates tzdata && mkdir -p /app/data && chown 10001:10001 /app/data
WORKDIR /app
COPY --from=server /out/magnet-player /app/magnet-player
COPY server/config.example.yaml /app/config.yaml
COPY LICENSE THIRD_PARTY_NOTICES.md /app/
COPY --from=web /src/dist/licenses-web.txt /app/
COPY --from=server /src/dist/licenses-server.txt /app/
USER 10001:10001
ENV MP_SERVER_LISTEN=0.0.0.0:8080
VOLUME ["/app/data"]
EXPOSE 8080 42069/tcp 42069/udp
HEALTHCHECK --interval=15s --timeout=4s --start-period=5s --retries=4 CMD wget -q -O /dev/null http://127.0.0.1:8080/ || exit 1
ENTRYPOINT ["/app/magnet-player"]
CMD ["-config", "/app/config.yaml"]
