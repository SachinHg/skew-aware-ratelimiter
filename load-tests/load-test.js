import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate, Trend, Counter } from 'k6/metrics';

// Custom metrics
const errorRate = new Rate('errors');
const responseTime = new Trend('response_time');
const requestsPerSecond = new Counter('requests_per_second');
const cacheHitRate = new Counter('cache_hits');
const circuitBreakerTrips = new Counter('circuit_breaker_trips');

// Test configuration
export const options = {
  stages: [
    // Ramp up
    { duration: '2m', target: 100 }, // Ramp up to 100 users over 2 minutes
    { duration: '5m', target: 100 }, // Stay at 100 users for 5 minutes
    { duration: '2m', target: 500 }, // Ramp up to 500 users over 2 minutes
    { duration: '5m', target: 500 }, // Stay at 500 users for 5 minutes
    { duration: '2m', target: 1000 }, // Ramp up to 1000 users over 2 minutes
    { duration: '5m', target: 1000 }, // Stay at 1000 users for 5 minutes
    { duration: '2m', target: 0 }, // Ramp down to 0 users over 2 minutes
  ],
  thresholds: {
    http_req_duration: ['p(95)<100'], // 95% of requests should be below 100ms
    http_req_failed: ['rate<0.01'], // Error rate should be below 1%
    errors: ['rate<0.01'],
  },
};

const BASE_URL = __ENV.RATE_LIMITER_URL || 'http://rate-limiter:8080';
const MONITORING_TOKEN = __ENV.MONITORING_TOKEN || 'test-token';

// Test scenarios
const scenarios = [
  {
    name: 'rate_limit_check',
    weight: 70,
    endpoint: '/api/rate-limit',
    method: 'POST',
    body: JSON.stringify({ key: 'user-${__VU}-${__ITER}', tokens: 1 }),
  },
  {
    name: 'health_check',
    weight: 20,
    endpoint: '/health',
    method: 'GET',
    headers: { 'Authorization': `Bearer ${MONITORING_TOKEN}` },
  },
  {
    name: 'metrics_check',
    weight: 10,
    endpoint: '/metrics',
    method: 'GET',
    headers: { 'Authorization': `Bearer ${MONITORING_TOKEN}` },
  },
];

export default function () {
  // Select random scenario based on weight
  const scenario = selectScenario(scenarios);
  
  // Generate unique user key
  const userKey = `user-${__VU}-${__ITER}-${Date.now()}`;
  
  const headers = {
    'Content-Type': 'application/json',
    'User-Agent': `k6-load-test-${__VU}`,
    'X-Forwarded-For': `192.168.1.${__VU % 254 + 1}`,
    ...scenario.headers,
  };

  const params = {
    headers: headers,
    timeout: '30s',
  };

  let response;
  const startTime = Date.now();

  if (scenario.method === 'GET') {
    response = http.get(`${BASE_URL}${scenario.endpoint}`, params);
  } else if (scenario.method === 'POST') {
    const body = scenario.body ? scenario.body.replace('${__VU}', __VU).replace('${__ITER}', __ITER) : '';
    response = http.post(`${BASE_URL}${scenario.endpoint}`, body, params);
  }

  const endTime = Date.now();
  const duration = endTime - startTime;

  // Record metrics
  responseTime.add(duration);
  requestsPerSecond.add(1);
  errorRate.add(response.status >= 400);

  // Check response
  const success = check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
    'response time < 100ms': (r) => r.timings.duration < 100,
    'response has body': (r) => r.body.length > 0,
  });

  // Parse response for additional metrics
  if (response.status === 200) {
    try {
      const data = JSON.parse(response.body);
      if (data.cache && data.cache.hit_rate) {
        cacheHitRate.add(data.cache.hit_rate * 100);
      }
      if (data.circuit_breaker && data.circuit_breaker.state === 'Open') {
        circuitBreakerTrips.add(1);
      }
    } catch (e) {
      // Ignore parsing errors
    }
  }

  // Rate limiting specific checks
  if (response.status === 429) {
    check(response, {
      'rate limit response has retry-after': (r) => r.headers['Retry-After'] !== undefined,
      'rate limit response has X-RateLimit headers': (r) => 
        r.headers['X-RateLimit-Limit'] !== undefined && 
        r.headers['X-RateLimit-Remaining'] !== undefined,
    });
  }

  // Simulate realistic user behavior
  sleep(Math.random() * 0.1 + 0.05); // 50-150ms between requests
}

function selectScenario(scenarios) {
  const totalWeight = scenarios.reduce((sum, s) => sum + s.weight, 0);
  let random = Math.random() * totalWeight;
  
  for (const scenario of scenarios) {
    random -= scenario.weight;
    if (random <= 0) {
      return scenario;
    }
  }
  
  return scenarios[0];
}

export function handleSummary(data) {
  return {
    '/results/k6-summary.json': JSON.stringify(data, null, 2),
    '/results/k6-summary.txt': textSummary(data, { indent: ' ', enableColors: true }),
  };
}
