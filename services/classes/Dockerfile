# Build stage for Go service
FROM docker.io/golang:1.23-alpine AS go-builder

RUN apk add --no-cache gcc musl-dev sqlite-dev

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG BUILD_TIME
ARG VERSION

RUN CGO_ENABLED=1 GOOS=linux go build \
    -ldflags "-X main.BuildVersion=${VERSION:-dev} -X main.BuildTime=${BUILD_TIME:-unknown}" \
    -o /classes ./cmd/classes

# Build stage for Vue.js portal
FROM docker.io/node:20-alpine AS portal-builder

WORKDIR /app/portal
COPY portal/package*.json ./
RUN npm install

COPY portal/ ./
RUN npm run build

# Final stage
FROM docker.io/alpine:3.20

RUN apk add --no-cache ca-certificates sqlite-libs tzdata

LABEL maintainer="OpenCloud Classes" \
      org.opencontainers.image.title="OpenCloud Classes" \
      org.opencontainers.image.description="Assignment distribution service for OpenCloud"

WORKDIR /app

# Copy binary
COPY --from=go-builder /classes /app/classes

# Copy portal assets
COPY --from=portal-builder /app/portal/dist /app/portal/dist

# Create data directory
RUN mkdir -p /app/data

# Default environment
ENV CLASSES_HTTP_ADDR=0.0.0.0:9181 \
    CLASSES_DEBUG_ADDR=0.0.0.0:9180 \
    CLASSES_DB_DSN=/app/data/classes.db \
    CLASSES_PORTAL_ASSET_PATH=/app/portal/dist \
    CLASSES_PORTAL_ENABLED=true

EXPOSE 9181 9180

VOLUME ["/app/data"]

ENTRYPOINT ["/app/classes"]
CMD ["server"]
