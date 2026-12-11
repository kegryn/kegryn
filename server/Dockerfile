# syntax=docker/dockerfile:1

ARG GO_VERSION=1.26.10

FROM golang:${GO_VERSION}-alpine AS build

WORKDIR /src

RUN apk add --no-cache \
    ca-certificates \
    git \
    tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /out/server \
        ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /out/worker \
        ./cmd/worker

FROM alpine:3.22 AS runtime

WORKDIR /kegryn

RUN apk add --no-cache \
        ca-certificates \
        tzdata \
    && addgroup -S kegryn \
    && adduser -S -D -H -G kegryn kegryn

COPY --from=build /out/server /kegryn/server
COPY --from=build /out/worker /kegryn/worker

USER kegryn

EXPOSE 8080

CMD ["/kegryn/server"]

# Atlas and the immutable migration set are built as a separate target.
FROM arigaio/atlas:1.3.0-alpine AS migration-build

COPY migrations /migrations
RUN /atlas migrate hash --dir file:///migrations

FROM arigaio/atlas:1.3.0-alpine AS migrate

COPY --from=migration-build /migrations /migrations
ENTRYPOINT ["/atlas"]
