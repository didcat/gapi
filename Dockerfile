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
    CMD wget -q -O /dev/null "http://127.0.0.1:${PORT:-8080}/v1/ready" || exit 1

ENTRYPOINT ["/usr/local/bin/gapi"]
