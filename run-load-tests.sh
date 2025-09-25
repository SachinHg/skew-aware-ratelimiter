#!/bin/bash

set -e

echo "🚀 Starting Production Load Testing Suite"
echo "========================================="

# Configuration
COMPOSE_FILE="docker-compose.load-test.yml"
RESULTS_DIR="./load-test-results"
ENV_FILE=".env"

# Create results directory
mkdir -p $RESULTS_DIR

# Check if .env file exists
if [ ! -f "$ENV_FILE" ]; then
    echo "⚠️  No .env file found. Creating from template..."
    cp env.example $ENV_FILE
    echo "📝 Please edit .env file with your configuration before running tests"
    echo "   Key variables to set:"
    echo "   - REDIS_PASSWORD (use a strong password)"
    echo "   - MONITORING_AUTH_TOKEN (use a secure token)"
    echo "   - RL_LIMIT (rate limit per key)"
    echo "   - RL_BURST (burst capacity)"
    echo ""
    read -p "Press Enter to continue after editing .env file..."
fi

echo "🔧 Configuration:"
echo "  Compose file: $COMPOSE_FILE"
echo "  Results directory: $RESULTS_DIR"
echo "  Environment file: $ENV_FILE"
echo ""

# Load environment variables
if [ -f "$ENV_FILE" ]; then
    export $(grep -v '^#' $ENV_FILE | xargs)
    echo "✅ Environment variables loaded"
else
    echo "❌ No environment file found"
    exit 1
fi

# Build the application
echo "🔨 Building rate limiter application..."
docker build -t rate-limiter:latest .

# Start the load test environment
echo "🐳 Starting load test environment..."
docker-compose -f $COMPOSE_FILE up -d

# Wait for services to be ready
echo "⏳ Waiting for services to be ready..."
sleep 30

# Check service health
echo "🔍 Checking service health..."

# Check Redis
if docker-compose -f $COMPOSE_FILE exec -T redis-master redis-cli --no-auth-warning -a "$REDIS_PASSWORD" ping | grep -q "PONG"; then
    echo "✅ Redis is healthy"
else
    echo "❌ Redis health check failed"
    exit 1
fi

# Check Rate Limiter
if curl -f -s -H "Authorization: Bearer $MONITORING_AUTH_TOKEN" "http://localhost:8080/health" > /dev/null; then
    echo "✅ Rate Limiter is healthy"
else
    echo "❌ Rate Limiter health check failed"
    exit 1
fi

# Check Prometheus
if curl -f -s "http://localhost:9090/-/healthy" > /dev/null; then
    echo "✅ Prometheus is healthy"
else
    echo "❌ Prometheus health check failed"
fi

# Check Grafana
if curl -f -s "http://localhost:3000/api/health" > /dev/null; then
    echo "✅ Grafana is healthy"
else
    echo "❌ Grafana health check failed"
fi

echo ""
echo "🧪 Starting load tests..."

# Run the load test orchestrator
docker-compose -f $COMPOSE_FILE run --rm load-test-orchestrator

echo ""
echo "📊 Load tests completed!"
echo ""
echo "📈 Access your monitoring dashboards:"
echo "  Grafana: http://localhost:3000 (admin/admin)"
echo "  Prometheus: http://localhost:9090"
echo "  Redis Insight: http://localhost:8001"
echo "  cAdvisor: http://localhost:8081"
echo ""
echo "📁 Results are available in: $RESULTS_DIR"
echo ""
echo "🔍 To view results:"
echo "  ls -la $RESULTS_DIR"
echo "  cat $RESULTS_DIR/load-test-summary.txt"
echo "  cat $RESULTS_DIR/comprehensive-load-test-report.json"
echo ""

# Ask if user wants to stop services
read -p "Do you want to stop the load test environment? (y/N): " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo "🛑 Stopping load test environment..."
    docker-compose -f $COMPOSE_FILE down
    echo "✅ Environment stopped"
else
    echo "🏃 Services are still running. Use 'docker-compose -f $COMPOSE_FILE down' to stop them."
fi

echo ""
echo "🎉 Load testing complete!"
