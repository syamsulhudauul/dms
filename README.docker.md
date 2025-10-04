# Docker Setup for MCP Server

This document explains how to run the MCP server using Docker and Podman.

## Prerequisites

- Docker or Podman installed
- Target service running in a separate container group/network

## Files Overview

- `Dockerfile` - Multi-stage build for the MCP server
- `docker-compose.yml` - Production setup
- `docker-compose.test.yml` - Testing setup with verbose logging
- `config.docker.json` - Docker-specific configuration with network hostnames
- `.dockerignore` - Optimizes build context

## Quick Start

### 1. Build and Run with Docker Compose

```bash
# For production
docker-compose up --build

# For testing (with debug logging)
docker-compose -f docker-compose.test.yml up --build
```

### 2. Using Podman

```bash
# Build the image
podman build -t mcp-server .

# Run with podman-compose (if available)
podman-compose up --build

# Or run manually
podman run -d \
  --name mcp-server \
  -p 8080:8080 \
  -p 8081:8081 \
  -v ./config.docker.json:/app/config.json:ro \
  --network target-network \
  mcp-server
```

## Network Configuration

### Target Service Network

The MCP server needs to connect to your target service. Ensure:

1. **Target service is running** in a Docker network named `target-network`
2. **Target service is accessible** at hostname `target-service` on port `8080`

### Creating the Target Network

If the target service network doesn't exist:

```bash
# Create the network
docker network create target-network

# Run your target service in this network
docker run -d \
  --name target-service \
  --network target-network \
  -p 8080:8080 \
  your-target-service-image
```

### Alternative: Custom Network Name

If your target service uses a different network name, update `docker-compose.yml`:

```yaml
networks:
  target-network:
    external: true
    name: your-custom-network-name  # Change this
```

## Configuration

### Environment Variables

The following environment variables can be set:

- `REDIS_URL` - Redis connection URL (default: `redis://redis:6379`)
- `TARGET_SERVICE_URL` - Target service base URL (default: `http://target-service:8080/api/v1`)
- `LOG_LEVEL` - Logging level (`debug`, `info`, `warn`, `error`)

### Configuration Files

- **Local development**: Use `config.json` with `localhost` URLs
- **Docker deployment**: Use `config.docker.json` with Docker network hostnames

## Health Checks

Both Redis and MCP server include health checks:

- **Redis**: `redis-cli ping`
- **MCP Server**: HTTP GET to `/health` endpoint

## Ports

- `8080` - HTTP API server
- `8081` - MCP protocol server
- `6379` - Redis (internal)

## Volumes

- `redis_data` - Persistent Redis data
- Configuration file mounted read-only

## Troubleshooting

### Connection Issues

1. **Check network connectivity**:
   ```bash
   docker exec mcp-server ping target-service
   ```

2. **Verify target service is running**:
   ```bash
   docker ps --filter "name=target-service"
   ```

3. **Check logs**:
   ```bash
   docker-compose logs mcp-server
   docker-compose logs redis
   ```

### Build Issues

1. **Clear build cache**:
   ```bash
   docker-compose build --no-cache
   ```

2. **Check .dockerignore**:
   Ensure necessary files aren't excluded

### Network Issues

1. **List networks**:
   ```bash
   docker network ls
   ```

2. **Inspect target network**:
   ```bash
   docker network inspect target-network
   ```

3. **Connect to existing network**:
   ```bash
   docker network connect target-network mcp-server
   ```

## Development Workflow

1. **Make code changes**
2. **Rebuild and restart**:
   ```bash
   docker-compose down
   docker-compose up --build
   ```

3. **View logs**:
   ```bash
   docker-compose logs -f mcp-server
   ```

## Security Notes

- MCP server runs as non-root user (uid: 1001)
- Configuration files mounted read-only
- Health checks included for monitoring
- Redis data persisted in named volume

## Performance Optimization

- Multi-stage build reduces image size
- `.dockerignore` optimizes build context
- Alpine Linux base image for minimal footprint
- Health checks prevent traffic to unhealthy containers