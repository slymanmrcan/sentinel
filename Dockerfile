# Build stage
FROM golang:1.27.5-bookworm AS builder
WORKDIR /app

# Copy dependency manifests
COPY go.mod go.sum ./
RUN go mod download

# Copy source code and build the API entrypoint
COPY . .
RUN CGO_ENABLED=1 GOOS=linux go build -ldflags="-w -s" -o sentinel ./cmd/api

# Run stage
FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates systemd && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=builder /app/sentinel /app/sentinel
COPY docker-entrypoint.sh /app/

# systemctl checks this path before connecting to the bus under HOST_ROOT.
RUN ln -s /host/root/run/systemd/system /run/systemd/system

# Expose HTTP port
EXPOSE 8000

# Environment variables
ENV PORT=8000
ENV DB_PATH=/data/metrics.db

# Seed a private, writable directory for new volumes. Bind mounts keep host ownership.
RUN install -d -m 0700 -o 65532 -g 65532 /data
VOLUME /data
USER 65532:65532

HEALTHCHECK --interval=30s --timeout=4s --start-period=15s --retries=3 CMD ["/app/sentinel", "healthcheck"]

ENTRYPOINT ["/bin/sh", "/app/docker-entrypoint.sh"]
CMD ["/app/sentinel"]
