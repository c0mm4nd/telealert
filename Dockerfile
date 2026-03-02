FROM golang:1.22-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git gcc musl-dev sqlite-dev

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=1 GOOS=linux go build -a -installsuffix cgo -o telealert ./cmd/telealert

# Final stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates sqlite

WORKDIR /root/

# Copy binary from builder
COPY --from=builder /app/telealert .

# Copy configs and migrations
COPY --from=builder /app/configs ./configs
COPY --from=builder /app/migrations ./migrations

# Create data and logs directories
RUN mkdir -p data logs backups

# Expose health check port (if needed)
EXPOSE 8080

CMD ["./telealert"]
