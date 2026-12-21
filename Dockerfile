# Stage 1: Build React 19 + Vite frontend
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm install --legacy-peer-deps
COPY web/ ./
COPY sdk/ ../sdk/
RUN npm run build

# Stage 2: Build static pure-Go binary (CGO_ENABLED=0) with embedded frontend & SDK
FROM golang:1.26-alpine AS go-builder
ENV GOTOOLCHAIN=auto
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY --from=web-builder /src/internal/webembed/dist ./internal/webembed/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/traction ./cmd/traction

# Stage 3: Minimal production runtime image (ready for Hangar / Docker)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata su-exec && \
    addgroup -S traction && adduser -S traction -G traction && \
    mkdir -p /data/replays && chown -R traction:traction /data

WORKDIR /app
COPY --from=go-builder /out/traction /usr/local/bin/traction

RUN printf '#!/bin/sh\nset -e\nmkdir -p /data/replays\nchown -R traction:traction /data\nexec su-exec traction /usr/local/bin/traction "$@"\n' > /usr/local/bin/entrypoint.sh && \
    chmod +x /usr/local/bin/entrypoint.sh

ENV PORT=8080 \
    MODE=standalone \
    DB_PATH=/data/analytics.db \
    REPLAY_DIR=/data/replays \
    SELF_HOSTED=true \
    APP_ENV=production

EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:${PORT}/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
