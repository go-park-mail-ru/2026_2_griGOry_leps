FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /bin/goget/ ./cmd/...

FROM alpine:3.23 AS app
WORKDIR /app
RUN adduser -D goget && mkdir uploads && chown goget uploads
COPY --from=build /bin/goget/ /usr/local/bin/
USER goget

FROM postgres:18-bookworm AS database
ARG TARGETARCH
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl pgbadger \
    && case "$TARGETARCH" in amd64) arch=x86_64 ;; arm64) arch=arm64 ;; *) exit 1 ;; esac \
    && curl -fsSL --retry 3 "https://github.com/pressly/goose/releases/download/v3.29.0/goose_linux_$arch" -o /usr/local/bin/goose \
    && chmod 755 /usr/local/bin/goose && goose -version && rm -rf /var/lib/apt/lists/*
COPY deploy/postgres/hw3.conf deploy/compose/postgresql.conf deploy/compose/pg_hba.conf /etc/goget/
COPY migrations/auth /opt/goget/migrations/auth
COPY migrations/ads /opt/goget/migrations/ads
COPY db/admin/*.sql /opt/goget/admin/
COPY db/seed_*.sql /opt/goget/
COPY deploy/compose/setup.sh /opt/goget/
