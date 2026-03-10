# =============================================
# SDHAN Coordinator Server Dockerfile (Go implementation)
# =============================================

FROM docker.xuanyuan.me/golang:1.21-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git

# Set working directory
WORKDIR /build/sdhan

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the coordinator
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /sdhan/coordinator ./cmd/sdhand

# =============================================
# Runtime image
# =============================================

FROM dockerproxy.net/library/alpine:3.23.3

# Install runtime dependencies
RUN apk add --no-cache ca-certificates

# Create user
RUN addgroup -S sdhan && adduser -S sdhan -G sdhan

# Create directories
RUN mkdir -p /var/lib/sdhan /var/log/sdhan && \
    chown -R sdhan:sdhan /var/lib/sdhan /var/log/sdhan

# Copy binary from builder
COPY --from=builder /sdhan/coordinator /usr/local/bin/sdhan-coordinator

# Environment variables
ENV SDHAN_LOG_LEVEL=info

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:51821/health || exit 1

# Expose coordinator port
EXPOSE 51821

# Switch to non-root user
USER sdhan

# Entrypoint
ENTRYPOINT ["sdhan-coordinator", "--port", "51821", "--host", "0.0.0.0", "--subnet", "10.10.170.0/24", "--db", "/var/lib/sdhan/coordinator.json"]
