# 🧪 **Load Testing Guide - Production Validation**

## **Overview**

This comprehensive load testing suite validates whether our rate limiter can handle real production workloads. It simulates various traffic patterns and provides detailed performance metrics.

---

## **🚀 Quick Start**

### **1. Run All Load Tests**
```bash
# Make script executable (if not already)
chmod +x run-load-tests.sh

# Run the complete load testing suite
./run-load-tests.sh
```

### **2. Manual Setup**
```bash
# Copy environment configuration
cp env.example .env

# Edit configuration (optional)
nano .env

# Start load test environment
docker-compose -f docker-compose.load-test.yml up -d

# Run specific tests
docker-compose -f docker-compose.load-test.yml run --rm k6-load-test
```

---

## **📊 Test Scenarios**

### **1. Basic Load Test**
- **Users**: 100 concurrent
- **Duration**: 4 minutes
- **Purpose**: Validate basic functionality under normal load
- **Expected**: All requests should complete successfully

### **2. Stress Test**
- **Users**: 1,000 concurrent
- **Duration**: 9 minutes
- **Purpose**: Test system limits and breaking point
- **Expected**: System should handle load with acceptable performance

### **3. Spike Test**
- **Users**: 100 → 2,000 (sudden spike)
- **Duration**: 5 minutes
- **Purpose**: Test system resilience to traffic spikes
- **Expected**: System should gracefully handle sudden load increases

### **4. Volume Test**
- **Users**: 500 concurrent
- **Duration**: 14 minutes
- **Purpose**: Test sustained high-volume traffic
- **Expected**: Consistent performance over extended period

### **5. Endurance Test**
- **Users**: 200 concurrent
- **Duration**: 34 minutes
- **Purpose**: Test for memory leaks and long-term stability
- **Expected**: No performance degradation over time

---

## **📈 Performance Thresholds**

### **✅ Production Ready Criteria**
| **Metric** | **Excellent** | **Good** | **Acceptable** | **Poor** |
|------------|---------------|----------|----------------|----------|
| **P95 Latency** | < 50ms | < 100ms | < 200ms | > 200ms |
| **Error Rate** | < 1% | < 5% | < 10% | > 10% |
| **Throughput** | > 1000 RPS | > 500 RPS | > 100 RPS | < 100 RPS |
| **Cache Hit Rate** | > 90% | > 80% | > 70% | < 70% |

### **🎯 Success Criteria**
- **95th percentile latency** < 100ms
- **Error rate** < 1%
- **Requests per second** > 500
- **System stability** under all test scenarios

---

## **🔧 Configuration**

### **Environment Variables**
```bash
# Redis Configuration
REDIS_PASSWORD=your_secure_password
REDIS_USE_TLS=false

# Rate Limiter Configuration
RL_LIMIT=1000                    # Tokens per key
RL_BURST=100                     # Burst capacity
RL_REFILL_RATE=100.0             # Tokens per second
RL_ENABLE_SKEW_DETECTION=true    # Enable skew detection
RL_CONSERVATIVE_MODE=true        # Enable conservative mode
RL_CACHE_SIZE=10000              # Cache size
RL_CACHE_TTL=30s                 # Cache TTL

# Monitoring
MONITORING_AUTH_TOKEN=your_monitoring_token
GRAFANA_PASSWORD=admin

# Load Test Configuration
CONCURRENT_USERS=1000            # Default concurrent users
REQUESTS_PER_USER=100            # Requests per user
TEST_DURATION=300s               # Test duration
```

### **Test Scenarios**
```bash
# Run specific scenarios
TEST_SCENARIOS="basic,stress,spike"  # Comma-separated list

# Available scenarios:
# - basic: Basic load test
# - stress: High load test
# - spike: Traffic spike test
# - volume: High volume test
# - endurance: Long duration test
```

---

## **📊 Monitoring & Metrics**

### **Grafana Dashboards**
- **URL**: http://localhost:3000
- **Username**: admin
- **Password**: admin (or set via GRAFANA_PASSWORD)

### **Prometheus Metrics**
- **URL**: http://localhost:9090
- **Metrics Endpoint**: /metrics

### **Redis Monitoring**
- **RedisInsight**: http://localhost:8001
- **Direct Access**: redis-cli -h localhost -p 6379 -a $REDIS_PASSWORD

### **System Monitoring**
- **cAdvisor**: http://localhost:8081
- **Container metrics** and resource usage

---

## **📁 Results & Reports**

### **Generated Files**
```
load-test-results/
├── comprehensive-load-test-report.json    # Detailed JSON report
├── load-test-summary.txt                  # Human-readable summary
├── k6-summary.json                       # K6 test results
├── go-load-test-results.json             # Go load tester results
├── ab-results.txt                        # Apache Bench results
└── [scenario]-test-results.json          # Individual scenario results
```

### **Report Contents**
- **Performance metrics** (latency, throughput, error rate)
- **System assessment** (excellent/good/acceptable/poor)
- **Production readiness** evaluation
- **Recommendations** for optimization
- **Comparison** across test scenarios

---

## **🔍 Interpreting Results**

### **Production Readiness Assessment**
- **✅ READY**: All tests show excellent/good performance
- **⚠️ CONDITIONAL**: Performance is acceptable with monitoring
- **❌ NOT READY**: Performance issues need to be addressed

### **Performance Analysis**
```bash
# View summary report
cat load-test-results/load-test-summary.txt

# View detailed JSON report
jq '.' load-test-results/comprehensive-load-test-report.json

# Check specific metrics
jq '.scenario_results.stress.metrics' load-test-results/comprehensive-load-test-report.json
```

### **Common Issues & Solutions**

#### **High Latency (> 200ms)**
- **Cause**: Redis connection issues, network latency
- **Solution**: Optimize Redis configuration, check network
- **Tuning**: Increase Redis memory, optimize Lua scripts

#### **High Error Rate (> 5%)**
- **Cause**: System overload, resource exhaustion
- **Solution**: Scale horizontally, optimize resource allocation
- **Tuning**: Increase CPU/memory limits, tune garbage collection

#### **Low Throughput (< 100 RPS)**
- **Cause**: Bottlenecks in processing, inefficient algorithms
- **Solution**: Profile application, optimize critical paths
- **Tuning**: Enable caching, optimize database queries

#### **Cache Miss Rate High (> 30%)**
- **Cause**: Cache size too small, TTL too short
- **Solution**: Increase cache size, adjust TTL
- **Tuning**: Implement cache warming, optimize eviction policy

---

## **🛠️ Troubleshooting**

### **Common Issues**

#### **Services Won't Start**
```bash
# Check Docker Compose logs
docker-compose -f docker-compose.load-test.yml logs

# Check individual service logs
docker-compose -f docker-compose.load-test.yml logs rate-limiter
docker-compose -f docker-compose.load-test.yml logs redis-master
```

#### **Health Checks Failing**
```bash
# Check Redis connectivity
docker-compose -f docker-compose.load-test.yml exec redis-master redis-cli ping

# Check rate limiter health
curl -H "Authorization: Bearer $MONITORING_AUTH_TOKEN" http://localhost:8080/health

# Check service status
docker-compose -f docker-compose.load-test.yml ps
```

#### **Load Tests Failing**
```bash
# Check load tester logs
docker-compose -f docker-compose.load-test.yml logs k6-load-test
docker-compose -f docker-compose.load-test.yml logs go-load-test

# Verify rate limiter is responding
curl -X POST http://localhost:8080/api/rate-limit \
  -H "Content-Type: application/json" \
  -d '{"key":"test-key","tokens":1}'
```

### **Performance Issues**

#### **High Memory Usage**
```bash
# Check memory usage
docker stats

# Monitor Redis memory
docker-compose -f docker-compose.load-test.yml exec redis-master redis-cli info memory

# Check application memory
curl -H "Authorization: Bearer $MONITORING_AUTH_TOKEN" http://localhost:8080/metrics | grep memory
```

#### **High CPU Usage**
```bash
# Check CPU usage
docker stats

# Monitor system resources
docker-compose -f docker-compose.load-test.yml exec rate-limiter top
```

---

## **🚀 Advanced Usage**

### **Custom Load Tests**
```bash
# Create custom K6 script
cat > custom-test.js << EOF
import http from 'k6/http';

export const options = {
  stages: [
    { duration: '1m', target: 50 },
    { duration: '2m', target: 100 },
    { duration: '1m', target: 0 },
  ],
};

export default function () {
  const response = http.post('http://rate-limiter:8080/api/rate-limit', JSON.stringify({
    key: 'custom-test-' + __VU,
    tokens: 1
  }), {
    headers: { 'Content-Type': 'application/json' },
  });
}
EOF

# Run custom test
docker run --rm -i grafana/k6 run - < custom-test.js
```

### **Stress Testing**
```bash
# Run extreme stress test
CONCURRENT_USERS=5000 REQUESTS_PER_USER=1000 ./run-load-tests.sh

# Run with custom configuration
RL_LIMIT=10000 RL_BURST=1000 docker-compose -f docker-compose.load-test.yml up -d
```

### **Monitoring During Tests**
```bash
# Real-time monitoring
watch -n 1 'curl -s -H "Authorization: Bearer $MONITORING_AUTH_TOKEN" http://localhost:8080/metrics | grep -E "(requests|latency|errors)"'

# Redis monitoring
watch -n 1 'docker-compose -f docker-compose.load-test.yml exec redis-master redis-cli info stats'
```

---

## **📋 Production Deployment Checklist**

### **Before Production**
- [ ] All load tests pass with "READY" assessment
- [ ] P95 latency < 100ms under expected load
- [ ] Error rate < 1% under stress conditions
- [ ] System recovers gracefully from failures
- [ ] Cache hit rate > 80% under normal load
- [ ] Memory usage stable over endurance tests
- [ ] Circuit breaker triggers appropriately

### **Production Monitoring**
- [ ] Set up alerts for error rate > 5%
- [ ] Set up alerts for latency > 200ms
- [ ] Monitor cache hit rate and performance
- [ ] Track circuit breaker state changes
- [ ] Monitor Redis memory and connection count
- [ ] Set up automated scaling based on load

---

## **🎯 Success Metrics**

### **Performance Targets**
- **Latency**: P95 < 100ms, P99 < 200ms
- **Throughput**: > 1000 RPS sustained
- **Error Rate**: < 1% under normal load
- **Availability**: > 99.9% uptime
- **Cache Hit Rate**: > 80% for frequently accessed keys

### **Reliability Targets**
- **Recovery Time**: < 30 seconds from failures
- **Data Consistency**: 100% accuracy
- **Memory Stability**: No leaks over 24+ hours
- **Circuit Breaker**: Appropriate triggering and recovery

---

**🧪 This load testing suite provides comprehensive validation of your rate limiter's production readiness!**
