# Stage 1: Build React Web SPA
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY web/ ./
RUN npm run build

# Stage 2: Build Go backend binary
FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/spotiwoop ./cmd/resolve

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
WORKDIR /app
COPY --from=backend /out/spotiwoop /app/spotiwoop
COPY --from=web /src/web/dist /app/web/dist
RUN mkdir -p /data && chown -R app:app /app /data
USER app
ENV DATA_DIR=/data \
    STATIC_DIR=/app/web/dist
EXPOSE 8090
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8090/api/health || exit 1
ENTRYPOINT ["/app/spotiwoop", "-serve", ":8090", "-static", "/app/web/dist"]
