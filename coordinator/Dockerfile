# =============================================
# SD-LAN Coordinator Server Dockerfile
# Python FastAPI server with SQLite
#
# Build with: podman build -t sd-lan-coordinator -f coordinator/Dockerfile .
# Build with Docker: docker build -t sd-lan-coordinator -f coordinator/Dockerfile .
# =============================================

# Build stage
FROM docker.io/python:3.11-slim AS builder

WORKDIR /build

# Install build dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
    gcc \
    && rm -rf /var/lib/apt/lists/*

# Copy requirements and install
COPY requirements.txt .
RUN pip install --no-cache-dir --prefix=/install -r requirements.txt

# Runtime stage
FROM docker.io/python:3.11-slim AS runtime

# Install runtime dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
    curl \
    && rm -rf /var/lib/apt/lists/*

# Create user
RUN groupadd -r sdlan && useradd -r -g sdlan -d /sd-lan -s /bin/false sdlan

# Create directories
WORKDIR /sd-lan
RUN mkdir -p /data /var/log/sd-lan && \
    chown -R sdlan:sdlan /data /var/log/sd-lan

# Copy Python packages from builder
COPY --from=builder /install /usr/local

# Copy application
COPY --chown=sdlan:sdlan . .

# Environment variables
ENV PYTHONUNBUFFERED=1
ENV SD_LAN_COORDINATOR_HOST=0.0.0.0
ENV SD_LAN_COORDINATOR_PORT=51821

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD curl -f http://localhost:51821/health || exit 1

# Switch to non-root user
USER sdlan

# Expose coordinator port
EXPOSE 51821

# Entrypoint
ENTRYPOINT ["python", "main.py"]
