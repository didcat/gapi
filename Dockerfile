FROM golang:1.27.4-alpine3.24 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/gapi ./cmd/gapi

FROM alpine:3.24
COPY --from=build /out/gapi /usr/local/bin/gapi
USER 65534:65534
EXPOSE 8080

HEALTHCHECK --interval=5s --timeout=3s --start-period=5s \
    CMD key=$(cat /run/gapi/probe-key) && \
        printf 'GET /v1/ready HTTP/1.1\r\nHost: localhost\r\nX-API-Key: %s\r\nConnection: close\r\n\r\n' "$key" \
        | nc -w 2 127.0.0.1 "${PORT:-8080}" | grep -q '^HTTP/1\.[01] 200 '

ENTRYPOINT ["/usr/local/bin/gapi"]
