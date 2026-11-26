FROM bufbuild/buf:1.61.0 AS buf

FROM golang:1.27-alpine AS build

COPY --from=buf /usr/local/bin/buf /usr/local/bin/buf

WORKDIR /workspace
COPY proto ./proto
COPY server ./server

WORKDIR /workspace/server
RUN go mod download
RUN buf generate ../proto --template ../proto/buf.gen.yaml
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.22

RUN addgroup -S kegryn && adduser -S -G kegryn kegryn
COPY --from=build /out/server /usr/local/bin/server

USER kegryn
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/server"]
