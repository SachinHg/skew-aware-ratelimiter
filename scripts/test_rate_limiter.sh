#!/bin/bash

# Test script for skew-aware rate limiter
# This script tests various rate limiting scenarios

set -e

BASE_URL="http://localhost:8080"
API_KEY="test-key-123"

echo "🧪 Testing Skew-Aware Rate Limiter"
echo "=================================="

# Function to make a request and show response
make_request() {
    local endpoint=$1
    local headers=$2
    local description=$3
    
    echo "📡 $description"
    echo "   Endpoint: $endpoint"
    
    if [ -n "$headers" ]; then
        response=$(curl -s -w "\n%{http_code}" -H "$headers" "$BASE_URL$endpoint")
    else
        response=$(curl -s -w "\n%{http_code}" "$BASE_URL$endpoint")
    fi
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | head -n -1)
    
    echo "   Status: $http_code"
    echo "   Response: $body"
    echo ""
}

# Wait for service to be ready
echo "⏳ Waiting for service to be ready..."
for i in {1..30}; do
    if curl -s "$BASE_URL/health" > /dev/null 2>&1; then
        echo "✅ Service is ready!"
        break
    fi
    echo "   Attempt $i/30..."
    sleep 2
done

# Test health endpoint
make_request "/health" "" "Testing health endpoint"

# Test metrics endpoint
make_request "/metrics" "" "Testing metrics endpoint"

# Test skew info endpoint
make_request "/skew" "" "Testing skew info endpoint"

# Test basic API endpoint
make_request "/" "" "Testing basic API endpoint"

# Test API endpoint with rate limiting
echo "🚀 Testing rate limiting scenarios..."
echo ""

# Test with API key
for i in {1..5}; do
    make_request "/api/data" "X-Api-Key: $API_KEY" "Request $i with API key"
    sleep 0.1
done

# Test without API key (IP-based limiting)
for i in {1..5}; do
    make_request "/api/data" "" "Request $i without API key (IP-based)"
    sleep 0.1
done

# Test rapid requests to trigger rate limiting
echo "⚡ Testing rapid requests to trigger rate limiting..."
for i in {1..10}; do
    make_request "/api/data" "X-Api-Key: $API_KEY" "Rapid request $i"
    sleep 0.05
done

# Show final metrics
echo "📊 Final metrics:"
make_request "/metrics" "" "Final metrics snapshot"

echo "✅ Rate limiter testing completed!"
echo ""
echo "💡 Tips:"
echo "   - Check /health for service status"
echo "   - Monitor /metrics for performance data"
echo "   - View /skew for clock skew information"
echo "   - Use X-Api-Key header for API-based rate limiting"
echo "   - Rate limits: 100 requests, 50 req/sec, burst 150"
