FROM golang:1.27-trixie AS build

WORKDIR /src
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/subscriber ./subscriber

FROM gcr.io/distroless/cc-debian13:nonroot
ENV SOLCLIENT_GLOBAL_PROP_SSL_LIB=libssl.so.3 \
    SOLCLIENT_GLOBAL_PROP_CRYPTO_LIB=libcrypto.so.3 \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/subscriber /usr/local/bin/subscriber
ENTRYPOINT ["/usr/local/bin/subscriber"]
