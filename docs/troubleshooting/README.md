# 🔧 **Troubleshooting Guide**

This comprehensive troubleshooting guide helps you diagnose and resolve issues with the Skew-Aware Rate Limiter.

## **📋 Table of Contents**

- [**Quick Diagnostics**](#quick-diagnostics)
- [**Common Issues**](#common-issues)
- [**Performance Issues**](#performance-issues)
- [**Configuration Issues**](#configuration-issues)
- [**Monitoring & Debugging**](#monitoring--debugging)
- [**Emergency Procedures**](#emergency-procedures)

---

## **⚡ Quick Diagnostics**

### **Health Check Commands**

```bash
# Check if rate limiter is running
curl -f http://localhost:8080/health

# Check detailed health status
curl -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/health | jq '.'

# Check metrics
curl -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.performance'

# Check Redis connectivity
docker-compose exec redis-master redis-cli ping
```

### **Quick Status Check**

```bash
#!/bin/bash
echo "🔍 Rate Limiter Diagnostics"
echo "=========================="

# Check service status
echo "📡 Service Status:"
docker-compose ps

# Check health
echo -e "\n🏥 Health Check:"
curl -s http://localhost:8080/health | jq -r '.status // "UNKNOWN"'

# Check Redis
echo -e "\n🗄️  Redis Status:"
docker-compose exec redis-master redis-cli ping 2>/dev/null || echo "Redis DOWN"

# Check metrics
echo -e "\n📊 Performance:"
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq -r '.performance.performance_grade // "UNKNOWN"'

# Check error rate
echo -e "\n❌ Error Rate:"
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq -r '.performance.error_rate // "UNKNOWN"'
```

---

## **🚨 Common Issues**

### **1. Rate Limiter Won't Start**

#### **Symptoms**
- Service fails to start
- Container exits immediately
- Connection refused errors

#### **Diagnosis**
```bash
# Check logs
docker-compose logs rate-limiter

# Check configuration
docker-compose exec rate-limiter env | grep -E "(REDIS|METRICS|RATE)"

# Check port availability
netstat -tulpn | grep :8080
```

#### **Solutions**

**Configuration Issues:**
```bash
# Missing required environment variables
export REDIS_PASSWORD="secure_password"
export METRICS_AUTH_TOKEN="secure_token"
docker-compose restart rate-limiter
```

**Port Conflicts:**
```bash
# Change port in docker-compose.yml
ports:
  - "8081:8080"  # Use port 8081 instead
```

**Redis Connection Issues:**
```bash
# Check Redis status
docker-compose logs redis-master

# Restart Redis
docker-compose restart redis-master

# Check Redis configuration
docker-compose exec redis-master redis-cli config get "*"
```

### **2. Authentication Errors**

#### **Symptoms**
- 401 Unauthorized errors
- "metrics auth token is required" errors
- Access denied to monitoring endpoints

#### **Diagnosis**
```bash
# Test without token
curl http://localhost:8080/metrics

# Test with wrong token
curl -H "Authorization: Bearer wrong_token" http://localhost:8080/metrics

# Test with correct token
curl -H "Authorization: Bearer secure_monitoring_token_456" http://localhost:8080/metrics
```

#### **Solutions**

**Missing Token:**
```bash
# Set environment variable
export METRICS_AUTH_TOKEN="secure_monitoring_token_456"
docker-compose restart rate-limiter
```

**Wrong Token Format:**
```bash
# Correct format
curl -H "Authorization: Bearer your_token_here" http://localhost:8080/metrics

# Wrong format (missing Bearer)
curl -H "Authorization: your_token_here" http://localhost:8080/metrics
```

### **3. Redis Connection Issues**

#### **Symptoms**
- "Redis connection failed" errors
- High latency
- Circuit breaker open

#### **Diagnosis**
```bash
# Check Redis connectivity
docker-compose exec redis-master redis-cli ping

# Check Redis logs
docker-compose logs redis-master

# Check network connectivity
docker-compose exec rate-limiter ping redis-master

# Check Redis configuration
docker-compose exec redis-master redis-cli config get "requirepass"
```

#### **Solutions**

**Authentication Issues:**
```bash
# Check password configuration
docker-compose exec rate-limiter env | grep REDIS_PASSWORD
docker-compose exec redis-master redis-cli config get "requirepass"

# Restart with correct password
export REDIS_PASSWORD="correct_password"
docker-compose restart rate-limiter redis-master
```

**Network Issues:**
```bash
# Check Docker network
docker network ls
docker network inspect rl-prod_load-test-network

# Recreate network
docker-compose down
docker-compose up -d
```

### **4. Rate Limiting Not Working**

#### **Symptoms**
- All requests allowed (no rate limiting)
- No rate limit headers in responses
- High success rate despite high load

#### **Diagnosis**
```bash
# Check rate limit configuration
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.metrics'

# Test with high load
for i in {1..100}; do
  curl -X GET http://localhost:8080/api/data \
    -H "X-Api-Key: test-user" \
    -w "%{http_code}\n" -s -o /dev/null
done | sort | uniq -c

# Check Redis keys
docker-compose exec redis-master redis-cli keys "rl:prod:*"
```

#### **Solutions**

**Configuration Issues:**
```bash
# Check rate limit settings
export RATE_LIMIT=100        # Maximum tokens
export BURST_LIMIT=50        # Burst capacity
export REFILL_RATE=10.0      # Tokens per second
docker-compose restart rate-limiter
```

**Redis Key Issues:**
```bash
# Clear old keys
docker-compose exec redis-master redis-cli flushdb

# Check key expiration
docker-compose exec redis-master redis-cli keys "rl:prod:*" | head -5 | xargs -I {} docker-compose exec redis-master redis-cli ttl {}
```

---

## **⚡ Performance Issues**

### **1. High Latency**

#### **Symptoms**
- Response times >100ms
- Slow API responses
- Timeout errors

#### **Diagnosis**
```bash
# Check performance metrics
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.performance'

# Check Redis performance
docker-compose exec redis-master redis-cli --latency

# Check system resources
docker stats
```

#### **Solutions**

**Redis Optimization:**
```bash
# Increase Redis memory
docker-compose exec redis-master redis-cli config set maxmemory 1gb
docker-compose exec redis-master redis-cli config set maxmemory-policy allkeys-lru

# Optimize Redis configuration
docker-compose exec redis-master redis-cli config set tcp-keepalive 60
docker-compose exec redis-master redis-cli config set timeout 0
```

**Application Optimization:**
```bash
# Enable caching
export RL_CACHE_SIZE=10000
export RL_CACHE_TTL=30s
docker-compose restart rate-limiter

# Optimize connection pooling
export REDIS_POOL_SIZE=20
export REDIS_MIN_IDLE_CONNS=10
docker-compose restart rate-limiter
```

### **2. High Memory Usage**

#### **Symptoms**
- High memory consumption
- Out of memory errors
- Slow garbage collection

#### **Diagnosis**
```bash
# Check memory usage
docker stats --no-stream

# Check Go memory stats
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.performance.memory_usage'

# Check Redis memory
docker-compose exec redis-master redis-cli info memory
```

#### **Solutions**

**Application Memory:**
```bash
# Reduce cache size
export RL_CACHE_SIZE=5000
docker-compose restart rate-limiter

# Optimize garbage collection
export GOGC=100
docker-compose restart rate-limiter
```

**Redis Memory:**
```bash
# Set memory limits
docker-compose exec redis-master redis-cli config set maxmemory 512mb
docker-compose exec redis-master redis-cli config set maxmemory-policy allkeys-lru

# Clear old keys
docker-compose exec redis-master redis-cli flushdb
```

### **3. Low Throughput**

#### **Symptoms**
- Low requests per second
- Queue buildup
- Timeout errors

#### **Diagnosis**
```bash
# Check throughput
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.performance.requests_per_second'

# Load test
ab -n 1000 -c 10 http://localhost:8080/api/data

# Check Redis performance
docker-compose exec redis-master redis-cli --latency-history
```

#### **Solutions**

**Connection Optimization:**
```bash
# Increase connection pool
export REDIS_POOL_SIZE=50
export REDIS_MIN_IDLE_CONNS=20
docker-compose restart rate-limiter

# Enable keep-alive
export REDIS_KEEPALIVE=true
docker-compose restart rate-limiter
```

**Batch Processing:**
```bash
# Enable batch processing
export RL_BATCH_SIZE=10
export RL_BATCH_TIMEOUT=100ms
docker-compose restart rate-limiter
```

---

## **⚙️ Configuration Issues**

### **1. Environment Variables**

#### **Required Variables**
```bash
# Redis Configuration
REDIS_ADDR=redis-master:6379
REDIS_PASSWORD=secure_password
REDIS_USE_TLS=false

# Rate Limiting
RATE_LIMIT=1000
BURST_LIMIT=100
REFILL_RATE=100.0

# Monitoring
METRICS_AUTH_TOKEN=secure_token
ENABLE_METRICS=true

# Advanced Features
ENABLE_SKEW_DETECTION=true
CONSERVATIVE_MODE=true
RL_CACHE_SIZE=10000
```

#### **Validation**
```bash
# Check all environment variables
docker-compose exec rate-limiter env | grep -E "(REDIS|RATE|METRICS|RL_)"

# Validate configuration
curl -s http://localhost:8080/health | jq '.status'
```

### **2. Redis Configuration**

#### **Security Settings**
```bash
# Set password
docker-compose exec redis-master redis-cli config set requirepass "secure_password"

# Enable TLS (if needed)
docker-compose exec redis-master redis-cli config set tls-port 6380
```

#### **Performance Settings**
```bash
# Memory optimization
docker-compose exec redis-master redis-cli config set maxmemory 1gb
docker-compose exec redis-master redis-cli config set maxmemory-policy allkeys-lru

# Connection optimization
docker-compose exec redis-master redis-cli config set tcp-keepalive 60
docker-compose exec redis-master redis-cli config set timeout 0
```

---

## **📊 Monitoring & Debugging**

### **1. Log Analysis**

#### **Application Logs**
```bash
# Follow logs in real-time
docker-compose logs -f rate-limiter

# Check recent logs
docker-compose logs --tail=100 rate-limiter

# Filter error logs
docker-compose logs rate-limiter | grep -i error
```

#### **Redis Logs**
```bash
# Redis logs
docker-compose logs -f redis-master

# Redis slow log
docker-compose exec redis-master redis-cli slowlog get 10
```

### **2. Metrics Analysis**

#### **Key Metrics to Monitor**
```bash
# Performance metrics
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.performance'

# Rate limiting metrics
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.metrics'

# Cache metrics
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.cache'

# Circuit breaker metrics
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.circuit_breaker'
```

#### **Health Monitoring**
```bash
# Overall health
curl -s http://localhost:8080/health | jq '.'

# Skew information
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/skew | jq '.'
```

### **3. Debug Mode**

#### **Enable Debug Logging**
```bash
# Set debug level
export LOG_LEVEL=debug
docker-compose restart rate-limiter

# Check debug logs
docker-compose logs -f rate-limiter | grep -i debug
```

#### **Verbose Mode**
```bash
# Enable verbose output
export VERBOSE=true
docker-compose restart rate-limiter
```

---

## **🚨 Emergency Procedures**

### **1. Service Recovery**

#### **Complete Service Restart**
```bash
# Stop all services
docker-compose down

# Clear Redis data (if needed)
docker volume rm rl-prod_redis-master-data

# Restart services
docker-compose up -d

# Wait for health check
sleep 30
curl -f http://localhost:8080/health
```

#### **Redis Recovery**
```bash
# Restart Redis
docker-compose restart redis-master

# Check Redis status
docker-compose exec redis-master redis-cli ping

# Clear corrupted data
docker-compose exec redis-master redis-cli flushdb
```

### **2. Failover Procedures**

#### **Circuit Breaker Reset**
```bash
# Check circuit breaker status
curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/metrics | jq '.circuit_breaker.state'

# Reset circuit breaker (restart service)
docker-compose restart rate-limiter
```

#### **Cache Clear**
```bash
# Clear application cache
curl -X POST -H "Authorization: Bearer secure_monitoring_token_456" \
  http://localhost:8080/admin/cache/clear

# Clear Redis cache
docker-compose exec redis-master redis-cli flushdb
```

### **3. Emergency Configuration**

#### **Disable Rate Limiting**
```bash
# Set very high limits
export RATE_LIMIT=999999
export BURST_LIMIT=999999
export REFILL_RATE=999999.0
docker-compose restart rate-limiter
```

#### **Disable Monitoring**
```bash
# Disable metrics collection
export ENABLE_METRICS=false
docker-compose restart rate-limiter
```

---

## **📞 Support & Escalation**

### **Information to Collect**

When reporting issues, please collect:

1. **System Information**
   ```bash
   docker-compose ps
   docker --version
   docker-compose --version
   ```

2. **Configuration**
   ```bash
   docker-compose exec rate-limiter env | grep -E "(REDIS|RATE|METRICS)"
   ```

3. **Logs**
   ```bash
   docker-compose logs --tail=1000 rate-limiter > rate-limiter.log
   docker-compose logs --tail=1000 redis-master > redis.log
   ```

4. **Metrics**
   ```bash
   curl -s -H "Authorization: Bearer secure_monitoring_token_456" \
     http://localhost:8080/metrics > metrics.json
   ```

5. **Health Status**
   ```bash
   curl -s http://localhost:8080/health > health.json
   ```

### **Common Error Codes**

| **HTTP Code** | **Meaning** | **Solution** |
|---------------|-------------|--------------|
| **401** | Unauthorized | Check `METRICS_AUTH_TOKEN` |
| **429** | Rate Limited | Normal behavior, check limits |
| **500** | Internal Error | Check Redis connection |
| **502** | Bad Gateway | Service not running |
| **503** | Service Unavailable | Circuit breaker open |

---

## **📚 Additional Resources**

- [**API Documentation**](../api/openapi.yaml)
- [**Configuration Guide**](../configuration/)
- [**Performance Tuning**](../performance/)
- [**Security Guide**](../security/)
- [**Deployment Guide**](../deployment/)

---

## **🤝 Contributing**

Found an issue not covered here? Please submit a pull request with additional troubleshooting steps!
