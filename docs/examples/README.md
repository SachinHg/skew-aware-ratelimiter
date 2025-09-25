# 🚀 **Rate Limiter Integration Examples**

This directory contains comprehensive integration examples for the Skew-Aware Rate Limiter across multiple programming languages and frameworks.

## **📋 Available Examples**

### **Web Languages**
- [**JavaScript/Node.js**](./javascript/) - Express.js, Fastify, and vanilla Node.js
- [**Python**](./python/) - Flask, FastAPI, Django, and asyncio
- [**PHP**](./php/) - Laravel, Symfony, and vanilla PHP
- [**Ruby**](./ruby/) - Rails, Sinatra, and Rack
- [**Go**](./go/) - Gin, Echo, and standard library
- [**Rust**](./rust/) - Axum, Warp, and Actix-web

### **Mobile & Desktop**
- [**Java**](./java/) - Spring Boot, Micronaut, and vanilla Java
- [**C#**](./csharp/) - ASP.NET Core, Minimal API, and Blazor
- [**Swift**](./swift/) - iOS and macOS applications
- [**Kotlin**](./kotlin/) - Android and JVM applications

### **Infrastructure & DevOps**
- [**Nginx**](./nginx/) - Reverse proxy configuration
- [**Apache**](./apache/) - HTTP server configuration
- [**Docker**](./docker/) - Containerization examples
- [**Kubernetes**](./kubernetes/) - Deployment manifests
- [**Terraform**](./terraform/) - Infrastructure as code

### **Monitoring & Observability**
- [**Prometheus**](./prometheus/) - Metrics collection
- [**Grafana**](./grafana/) - Dashboards and alerts
- [**Jaeger**](./jaeger/) - Distributed tracing
- [**ELK Stack**](./elk/) - Log aggregation

---

## **🔧 Quick Start**

### **1. Start the Rate Limiter**
```bash
# Using Docker Compose
docker-compose up -d

# Or build and run locally
go run cmd/example/main.go
```

### **2. Test Basic Integration**
```bash
# Test the API
curl -X GET http://localhost:8080/health \
  -H "Authorization: Bearer your-token"

# Test rate limiting
curl -X GET http://localhost:8080/api/data \
  -H "X-Api-Key: user-123"
```

### **3. Choose Your Language**
Navigate to your preferred language directory and follow the specific integration guide.

---

## **📊 Performance Characteristics**

### **Expected Performance**
- **Throughput**: 6,000+ requests per second
- **Latency**: <5ms average, <10ms P99
- **Availability**: 99.9% uptime
- **Concurrency**: 1,000+ concurrent users

### **Rate Limiting Behavior**
- **Token Bucket**: Smooth rate limiting with burst capacity
- **Sliding Window**: Strict window-based limits
- **Skew Detection**: Automatic clock synchronization
- **Conservative Mode**: Reduced limits during clock skew

---

## **🔐 Security Considerations**

### **Authentication**
- **API Keys**: Use `X-Api-Key` header for user identification
- **Monitoring**: Bearer token required for `/health`, `/metrics`, `/skew`
- **TLS**: Enable HTTPS in production

### **Input Validation**
- **Key Length**: Maximum 255 characters
- **Key Format**: Alphanumeric, hyphens, underscores only
- **Request Size**: Maximum 1MB payload

---

## **📈 Monitoring Integration**

### **Health Checks**
```bash
# Basic health check
curl http://localhost:8080/health

# Detailed metrics
curl http://localhost:8080/metrics \
  -H "Authorization: Bearer your-token"
```

### **Key Metrics to Monitor**
- **Request Rate**: Requests per second
- **Error Rate**: Percentage of failed requests
- **Latency**: P50, P95, P99 response times
- **Cache Hit Rate**: Cache efficiency
- **Circuit Breaker**: Fault tolerance status

---

## **🚨 Troubleshooting**

### **Common Issues**

#### **Rate Limiting Not Working**
```bash
# Check rate limiter status
curl http://localhost:8080/health

# Verify Redis connection
docker-compose logs redis-master
```

#### **High Latency**
```bash
# Check performance metrics
curl http://localhost:8080/metrics \
  -H "Authorization: Bearer your-token" | jq '.performance'
```

#### **Authentication Errors**
```bash
# Verify token format
curl http://localhost:8080/metrics \
  -H "Authorization: Bearer secure_monitoring_token_456"
```

### **Debug Mode**
```bash
# Enable debug logging
export LOG_LEVEL=debug
go run cmd/example/main.go
```

---

## **🔄 Rate Limiting Strategies**

### **Per-User Rate Limiting**
```javascript
// Use API key for user identification
const response = await fetch('/api/data', {
  headers: { 'X-Api-Key': 'user-123' }
});
```

### **Per-IP Rate Limiting**
```javascript
// No API key = IP-based limiting
const response = await fetch('/api/data');
```

### **Custom Key Generation**
```javascript
// Custom key function
const key = `custom:${userId}:${endpoint}`;
```

---

## **📚 Additional Resources**

- [**API Documentation**](../api/openapi.yaml) - Complete OpenAPI specification
- [**Configuration Guide**](../configuration/) - Environment variables and settings
- [**Deployment Guide**](../deployment/) - Production deployment strategies
- [**Performance Tuning**](../performance/) - Optimization recommendations
- [**Security Guide**](../security/) - Security best practices

---

## **🤝 Contributing**

We welcome contributions! Please see our [Contributing Guide](../../CONTRIBUTING.md) for details.

### **Adding New Examples**
1. Create a new directory for your language/framework
2. Include a `README.md` with setup instructions
3. Add working code examples
4. Update this main README

---

## **📄 License**

This project is licensed under the MIT License - see the [LICENSE](../../LICENSE) file for details.
