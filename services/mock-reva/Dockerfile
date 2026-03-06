FROM docker.io/golang:1.23-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /mock-reva ./cmd/mock-reva

FROM docker.io/alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=builder /mock-reva /app/mock-reva

ENV MOCK_REVA_GRPC_ADDR=0.0.0.0:9142 \
    MOCK_REVA_HTTP_ADDR=0.0.0.0:9143 \
    MOCK_REVA_BASE_URL=http://localhost:9143

EXPOSE 9142 9143

ENTRYPOINT ["/app/mock-reva"]
