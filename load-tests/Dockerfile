FROM golang:1.21-alpine AS builder

WORKDIR /app

# Install dependencies
RUN apk add --no-cache git

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the load tester
RUN go build -o load-tester ./load-tests/go-load-tester

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates curl

WORKDIR /root/

# Copy the binary from builder stage
COPY --from=builder /app/load-tester .

# Copy load test script
COPY load-tests/go-load-tester/main.go ./main.go

CMD ["./load-tester"]
