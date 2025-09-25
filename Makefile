GOPATH ?= /Users/sachin/go

.PHONY: build run redis test lint clean docker-build docker-run bench

# Build all packages
build:
	go build ./...

# Run the example server
run:
	go run ./cmd/example

# Start Redis with Docker Compose
redis:
	docker compose up -d redis

# Run all tests
test:
	go test ./... -race -count=1 -v

# Run tests with coverage
test-coverage:
	go test ./... -race -count=1 -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

# Run benchmarks
bench:
	go test ./... -bench=. -benchmem

# Lint code
lint:
	golangci-lint run

# Clean build artifacts
clean:
	go clean ./...
	rm -f coverage.out coverage.html

# Build Docker image
docker-build:
	docker build -t skew-rate-limiter .

# Run Docker container
docker-run: docker-build
	docker run -p 8080:8080 --network host skew-rate-limiter

# Start full stack (Redis + Rate Limiter)
up:
	docker compose up --build

# Stop all services
down:
	docker compose down

# Show logs
logs:
	docker compose logs -f

# Health check
health:
	curl -s http://localhost:8080/health | jq .

# Show metrics
metrics:
	curl -s http://localhost:8080/metrics | jq .

# Show skew info
skew:
	curl -s http://localhost:8080/skew | jq .
