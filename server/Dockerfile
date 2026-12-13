# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27.4

FROM oven/bun:1.4.5 AS email-build

WORKDIR /clients
COPY clients/package.json clients/bun.lock ./
COPY clients/apps/console/package.json apps/console/package.json
COPY clients/apps/web/package.json apps/web/package.json
COPY clients/packages/ui/package.json packages/ui/package.json
COPY clients/packages/utils/package.json packages/utils/package.json
COPY clients/packages/email/package.json packages/email/package.json
RUN bun install --frozen-lockfile --filter @kegryn/email
COPY clients/packages/email/ packages/email/
RUN cd packages/email && bun run build

FROM golang:${GO_VERSION}-bookworm AS build

WORKDIR /src

RUN apt-get update \
    && apt-get install -y --no-install-recommends protobuf-compiler libprotobuf-dev \
    && rm -rf /var/lib/apt/lists/*

COPY server/go.mod server/go.sum ./
# Keep plugin versions aligned with proto/buf.gen.yaml.
RUN --mount=type=secret,id=ca_bundle \
    if [ -f /run/secrets/ca_bundle ]; then \
        export SSL_CERT_FILE=/run/secrets/ca_bundle; \
    fi; \
    go mod download \
    && go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12 \
    && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

COPY proto /proto
COPY server/ .
COPY --from=email-build /clients/packages/email/out/ ./internal/platform/email/templates/
RUN mkdir -p gen \
    && protoc -I /proto -I /usr/include \
        --go_out=gen --go_opt=paths=source_relative \
        --go-grpc_out=gen --go-grpc_opt=paths=source_relative \
        /proto/kegryn/runtime/runtime.proto

RUN CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /out/server \
        ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /out/worker \
        ./cmd/worker \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
        -o /out/voice-signaling ./cmd/voice-signaling

FROM alpine:3.22 AS runtime

WORKDIR /kegryn

RUN addgroup -S -g 10001 kegryn \
    && adduser -S -D -H -u 10001 -G kegryn kegryn

COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build /out/server /kegryn/server
COPY --from=build /out/worker /kegryn/worker
COPY --from=build /out/voice-signaling /kegryn/voice-signaling

USER kegryn

EXPOSE 8080

CMD ["/kegryn/server"]

FROM golang:${GO_VERSION}-bookworm AS pki-build

WORKDIR /src
COPY server/go.mod ./
COPY server/cmd/runtime-pki ./cmd/runtime-pki
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/runtime-pki ./cmd/runtime-pki

FROM scratch AS runtime-pki

COPY --from=pki-build /out/runtime-pki /runtime-pki
ENTRYPOINT ["/runtime-pki"]

# Atlas and the immutable migration set are built as a separate target.
FROM arigaio/atlas:1.3.0-alpine AS migration-build

COPY server/migrations /migrations
RUN /atlas migrate hash --dir file:///migrations

FROM arigaio/atlas:1.3.0-alpine AS migrate

COPY --from=migration-build /migrations /migrations
ENTRYPOINT ["/atlas"]
