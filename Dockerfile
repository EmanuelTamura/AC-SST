# ==========================================================================
# AC-SST — imagen única (monolito modular): backend Go + frontends compilados.
# Se conserva la estructura multi-etapa de la plantilla original; la etapa de
# runtime Node.js/Express se reemplazó por el binario Go (ver README).
# ==========================================================================

# ETAPA 1: Portal de entrada (Astro) → servido en /
FROM node:20-alpine AS builder-portal
WORKDIR /src/portal
COPY apps/portal/package*.json ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY apps/portal/ ./
RUN npm run build

# ETAPA 2: App de campo (PWA, React + Vite) → servida en /app/
FROM node:20-alpine AS builder-pwa
WORKDIR /src/pwa
COPY apps/pwa/package*.json ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY apps/pwa/ ./
RUN npm run build

# ETAPA 3: Aplicación web de investigación y administración (React + Vite) → /admin/
FROM node:20-alpine AS builder-web
WORKDIR /src/web
COPY apps/admin/package*.json ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY apps/admin/ ./
RUN npm run build

# ETAPA 4: Backend Go (las migraciones SQL y la especificación OpenAPI se embeben en el binario)
FROM golang:1.26-alpine AS builder-go
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/acsst ./cmd/acsst

# ETAPA 5: Runtime mínimo
FROM alpine:3.20 AS runner
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S acsst && adduser -S -G acsst acsst \
    && mkdir -p /data/uploads && chown -R acsst:acsst /data
WORKDIR /app
COPY --from=builder-go /out/acsst /app/acsst
COPY --from=builder-portal /src/portal/dist /app/public/portal
COPY --from=builder-pwa /src/pwa/dist /app/public/pwa
COPY --from=builder-web /src/web/dist /app/public/admin

ENV APP_ENV=production \
    PORT=3000 \
    PUBLIC_DIR=/app/public \
    STORAGE_DIR=/data/uploads

USER acsst
EXPOSE 3000
VOLUME ["/data/uploads"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD wget -qO- http://127.0.0.1:3000/api/health >/dev/null 2>&1 || exit 1
CMD ["/app/acsst"]
