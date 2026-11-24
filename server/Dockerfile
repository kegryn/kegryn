FROM golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.22

RUN addgroup -S kegryn && adduser -S -G kegryn kegryn
COPY --from=build /out/server /usr/local/bin/kegryn-server

USER kegryn
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/kegryn-server"]
