#!/bin/bash

set -e

echo "🚀 Starting Load Test Orchestrator"
echo "=================================="

# Configuration
RATE_LIMITER_URL=${RATE_LIMITER_URL:-"http://rate-limiter:8080"}
MONITORING_TOKEN=${MONITORING_TOKEN:-"test-token"}
TEST_SCENARIOS=${TEST_SCENARIOS:-"basic,stress,spike,volume,endurance"}
RESULTS_DIR="/results"

# Create results directory
mkdir -p $RESULTS_DIR

echo "Configuration:"
echo "  Rate Limiter URL: $RATE_LIMITER_URL"
echo "  Monitoring Token: $MONITORING_TOKEN"
echo "  Test Scenarios: $TEST_SCENARIOS"
echo "  Results Directory: $RESULTS_DIR"
echo ""

# Wait for rate limiter to be ready
echo "⏳ Waiting for rate limiter to be ready..."
while ! curl -f -s -H "Authorization: Bearer $MONITORING_TOKEN" "$RATE_LIMITER_URL/health" > /dev/null; do
    echo "  Waiting for rate limiter..."
    sleep 5
done
echo "✅ Rate limiter is ready!"
echo ""

# Parse test scenarios
IFS=',' read -ra SCENARIOS <<< "$TEST_SCENARIOS"

# Run each test scenario
for scenario in "${SCENARIOS[@]}"; do
    echo "🧪 Running test scenario: $scenario"
    echo "=================================="
    
    case $scenario in
        "basic")
            run_basic_test
            ;;
        "stress")
            run_stress_test
            ;;
        "spike")
            run_spike_test
            ;;
        "volume")
            run_volume_test
            ;;
        "endurance")
            run_endurance_test
            ;;
        *)
            echo "❌ Unknown scenario: $scenario"
            continue
            ;;
    esac
    
    echo "✅ Completed scenario: $scenario"
    echo ""
done

# Generate comprehensive report
echo "📊 Generating comprehensive report..."
python3 generate_report.py

echo "🎉 Load testing completed!"
echo "Results are available in: $RESULTS_DIR"

# Function definitions
run_basic_test() {
    echo "Running basic load test (100 users, 2 minutes)..."
    
    # Update K6 config for basic test
    cat > /scripts/basic-test.js << EOF
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  stages: [
    { duration: '1m', target: 100 },
    { duration: '2m', target: 100 },
    { duration: '1m', target: 0 },
  ],
};

export default function () {
  const response = http.post('$RATE_LIMITER_URL/api/rate-limit', JSON.stringify({
    key: 'user-' + __VU + '-' + __ITER,
    tokens: 1
  }), {
    headers: { 'Content-Type': 'application/json' },
  });
  
  check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
  });
}
EOF
    
    # Run K6 test
    k6 run --out json=$RESULTS_DIR/basic-test-results.json /scripts/basic-test.js
}

run_stress_test() {
    echo "Running stress test (1000 users, 5 minutes)..."
    
    # Update K6 config for stress test
    cat > /scripts/stress-test.js << EOF
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  stages: [
    { duration: '2m', target: 1000 },
    { duration: '5m', target: 1000 },
    { duration: '2m', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<200'],
    http_req_failed: ['rate<0.05'],
  },
};

export default function () {
  const response = http.post('$RATE_LIMITER_URL/api/rate-limit', JSON.stringify({
    key: 'user-' + __VU + '-' + __ITER,
    tokens: 1
  }), {
    headers: { 'Content-Type': 'application/json' },
  });
  
  check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
  });
}
EOF
    
    # Run K6 test
    k6 run --out json=$RESULTS_DIR/stress-test-results.json /scripts/stress-test.js
}

run_spike_test() {
    echo "Running spike test (sudden load increase)..."
    
    # Update K6 config for spike test
    cat > /scripts/spike-test.js << EOF
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  stages: [
    { duration: '1m', target: 100 },
    { duration: '30s', target: 2000 }, // Sudden spike
    { duration: '2m', target: 2000 },
    { duration: '30s', target: 100 },
    { duration: '1m', target: 0 },
  ],
};

export default function () {
  const response = http.post('$RATE_LIMITER_URL/api/rate-limit', JSON.stringify({
    key: 'user-' + __VU + '-' + __ITER,
    tokens: 1
  }), {
    headers: { 'Content-Type': 'application/json' },
  });
  
  check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
  });
}
EOF
    
    # Run K6 test
    k6 run --out json=$RESULTS_DIR/spike-test-results.json /scripts/spike-test.js
}

run_volume_test() {
    echo "Running volume test (high request volume)..."
    
    # Update K6 config for volume test
    cat > /scripts/volume-test.js << EOF
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  stages: [
    { duration: '2m', target: 500 },
    { duration: '10m', target: 500 },
    { duration: '2m', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<100'],
    http_req_failed: ['rate<0.01'],
  },
};

export default function () {
  const response = http.post('$RATE_LIMITER_URL/api/rate-limit', JSON.stringify({
    key: 'user-' + __VU + '-' + __ITER,
    tokens: 1
  }), {
    headers: { 'Content-Type': 'application/json' },
  });
  
  check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
  });
}
EOF
    
    # Run K6 test
    k6 run --out json=$RESULTS_DIR/volume-test-results.json /scripts/volume-test.js
}

run_endurance_test() {
    echo "Running endurance test (sustained load)..."
    
    # Update K6 config for endurance test
    cat > /scripts/endurance-test.js << EOF
import http from 'k6/http';
import { check } from 'k6';

export const options = {
  stages: [
    { duration: '2m', target: 200 },
    { duration: '30m', target: 200 }, // 30 minutes sustained load
    { duration: '2m', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<150'],
    http_req_failed: ['rate<0.02'],
  },
};

export default function () {
  const response = http.post('$RATE_LIMITER_URL/api/rate-limit', JSON.stringify({
    key: 'user-' + __VU + '-' + __ITER,
    tokens: 1
  }), {
    headers: { 'Content-Type': 'application/json' },
  });
  
  check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
  });
}
EOF
    
    # Run K6 test
    k6 run --out json=$RESULTS_DIR/endurance-test-results.json /scripts/endurance-test.js
}
