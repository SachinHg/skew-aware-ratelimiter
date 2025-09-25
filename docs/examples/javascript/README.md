# 🟨 **JavaScript/Node.js Integration Examples**

This guide shows how to integrate the Skew-Aware Rate Limiter with JavaScript and Node.js applications.

## **📋 Table of Contents**

- [**Express.js Integration**](#expressjs-integration)
- [**Fastify Integration**](#fastify-integration)
- [**Vanilla Node.js**](#vanilla-nodejs)
- [**Client-Side JavaScript**](#client-side-javascript)
- [**Advanced Patterns**](#advanced-patterns)

---

## **🚀 Express.js Integration**

### **Basic Setup**

```javascript
const express = require('express');
const axios = require('axios');

const app = express();
const RATE_LIMITER_URL = process.env.RATE_LIMITER_URL || 'http://localhost:8080';

// Middleware to check rate limits
async function rateLimitMiddleware(req, res, next) {
  try {
    const key = req.headers['x-api-key'] || req.ip;
    const response = await axios.get(`${RATE_LIMITER_URL}/api/data`, {
      headers: {
        'X-Api-Key': key
      },
      validateStatus: (status) => status < 500 // Don't throw on 429
    });

    // Set rate limit headers
    res.set({
      'X-RateLimit-Limit': response.headers['x-ratelimit-limit'],
      'X-RateLimit-Remaining': response.headers['x-ratelimit-remaining'],
      'X-RateLimit-Reset': response.headers['x-ratelimit-reset']
    });

    if (response.status === 429) {
      res.status(429).json({
        error: 'Rate limit exceeded',
        message: 'Too many requests. Please try again later.',
        retry_after: response.headers['retry-after']
      });
      return;
    }

    next();
  } catch (error) {
    console.error('Rate limiter error:', error.message);
    // Fail open - allow request if rate limiter is down
    next();
  }
}

// Apply rate limiting to all routes
app.use(rateLimitMiddleware);

// Your API routes
app.get('/api/users', (req, res) => {
  res.json({ users: ['user1', 'user2'] });
});

app.get('/api/products', (req, res) => {
  res.json({ products: ['product1', 'product2'] });
});

app.listen(3000, () => {
  console.log('Server running on port 3000');
});
```

### **Advanced Express.js with Custom Keys**

```javascript
const express = require('express');
const axios = require('axios');

const app = express();
const RATE_LIMITER_URL = process.env.RATE_LIMITER_URL || 'http://localhost:8080';

// Custom key generation function
function generateRateLimitKey(req) {
  const userId = req.headers['x-user-id'];
  const endpoint = req.path;
  const method = req.method;
  
  if (userId) {
    return `user:${userId}:${method}:${endpoint}`;
  }
  
  return `ip:${req.ip}:${method}:${endpoint}`;
}

// Rate limiting middleware with custom keys
async function advancedRateLimitMiddleware(req, res, next) {
  try {
    const key = generateRateLimitKey(req);
    
    // Make request to rate limiter
    const response = await axios.post(`${RATE_LIMITER_URL}/api/rate-limit`, {
      key: key,
      tokens: 1
    }, {
      headers: {
        'Content-Type': 'application/json'
      },
      validateStatus: (status) => status < 500
    });

    // Set response headers
    res.set({
      'X-RateLimit-Limit': response.headers['x-ratelimit-limit'],
      'X-RateLimit-Remaining': response.headers['x-ratelimit-remaining'],
      'X-RateLimit-Reset': response.headers['x-ratelimit-reset']
    });

    if (response.status === 429) {
      res.status(429).json({
        error: 'Rate limit exceeded',
        message: `Rate limit exceeded for key: ${key}`,
        retry_after: response.headers['retry-after'],
        limit: response.headers['x-ratelimit-limit'],
        remaining: response.headers['x-ratelimit-remaining']
      });
      return;
    }

    next();
  } catch (error) {
    console.error('Rate limiter error:', error.message);
    // Fail open - allow request if rate limiter is down
    next();
  }
}

// Apply to specific routes
app.use('/api', advancedRateLimitMiddleware);

app.get('/api/users/:id', (req, res) => {
  res.json({ user: { id: req.params.id, name: 'John Doe' } });
});

app.listen(3000);
```

---

## **⚡ Fastify Integration**

### **Fastify Plugin**

```javascript
const fastify = require('fastify')({ logger: true });

// Rate limiter plugin
async function rateLimiterPlugin(fastify, options) {
  const { rateLimiterUrl = 'http://localhost:8080' } = options;

  fastify.addHook('preHandler', async (request, reply) => {
    try {
      const key = request.headers['x-api-key'] || request.ip;
      
      const response = await fastify.httpClient.get(`${rateLimiterUrl}/api/data`, {
        headers: { 'X-Api-Key': key },
        throwHttpErrors: false
      });

      // Set rate limit headers
      reply.header('X-RateLimit-Limit', response.headers['x-ratelimit-limit']);
      reply.header('X-RateLimit-Remaining', response.headers['x-ratelimit-remaining']);
      reply.header('X-RateLimit-Reset', response.headers['x-ratelimit-reset']);

      if (response.statusCode === 429) {
        reply.code(429).send({
          error: 'Rate limit exceeded',
          retry_after: response.headers['retry-after']
        });
        return;
      }
    } catch (error) {
      fastify.log.error('Rate limiter error:', error);
      // Fail open
    }
  });
}

// Register the plugin
fastify.register(rateLimiterPlugin, {
  rateLimiterUrl: process.env.RATE_LIMITER_URL
});

// Your routes
fastify.get('/api/data', async (request, reply) => {
  return { message: 'Data from Fastify' };
});

// Start server
fastify.listen(3000, (err, address) => {
  if (err) throw err;
  console.log(`Server listening on ${address}`);
});
```

---

## **🔧 Vanilla Node.js**

### **HTTP Client Integration**

```javascript
const http = require('http');
const https = require('https');

class RateLimiterClient {
  constructor(baseUrl = 'http://localhost:8080') {
    this.baseUrl = baseUrl;
    this.client = baseUrl.startsWith('https') ? https : http;
  }

  async checkRateLimit(key, tokens = 1) {
    return new Promise((resolve, reject) => {
      const data = JSON.stringify({ key, tokens });
      
      const options = {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Content-Length': Buffer.byteLength(data),
          'X-Api-Key': key
        }
      };

      const req = this.client.request(`${this.baseUrl}/api/rate-limit`, options, (res) => {
        let responseData = '';
        
        res.on('data', (chunk) => {
          responseData += chunk;
        });
        
        res.on('end', () => {
          const result = {
            allowed: res.statusCode === 200,
            statusCode: res.statusCode,
            headers: res.headers,
            data: responseData
          };
          resolve(result);
        });
      });

      req.on('error', reject);
      req.write(data);
      req.end();
    });
  }

  async getHealth() {
    return new Promise((resolve, reject) => {
      const options = {
        method: 'GET',
        headers: {
          'Authorization': `Bearer ${process.env.MONITORING_TOKEN || 'test-token'}`
        }
      };

      const req = this.client.request(`${this.baseUrl}/health`, options, (res) => {
        let data = '';
        res.on('data', (chunk) => data += chunk);
        res.on('end', () => resolve(JSON.parse(data)));
      });

      req.on('error', reject);
      req.end();
    });
  }
}

// Usage example
const rateLimiter = new RateLimiterClient();

async function handleRequest(req, res) {
  const key = req.headers['x-api-key'] || req.connection.remoteAddress;
  
  try {
    const result = await rateLimiter.checkRateLimit(key);
    
    if (!result.allowed) {
      res.writeHead(429, {
        'Content-Type': 'application/json',
        'Retry-After': result.headers['retry-after'] || 60
      });
      res.end(JSON.stringify({
        error: 'Rate limit exceeded',
        retry_after: result.headers['retry-after']
      }));
      return;
    }

    // Set rate limit headers
    res.setHeader('X-RateLimit-Limit', result.headers['x-ratelimit-limit']);
    res.setHeader('X-RateLimit-Remaining', result.headers['x-ratelimit-remaining']);
    res.setHeader('X-RateLimit-Reset', result.headers['x-ratelimit-reset']);

    // Process request
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ message: 'Request processed successfully' }));
    
  } catch (error) {
    console.error('Rate limiter error:', error);
    // Fail open
    res.writeHead(200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ message: 'Request processed (rate limiter unavailable)' }));
  }
}

const server = http.createServer(handleRequest);
server.listen(3000, () => {
  console.log('Server running on port 3000');
});
```

---

## **🌐 Client-Side JavaScript**

### **Browser Integration**

```javascript
class RateLimiterClient {
  constructor(baseUrl = 'http://localhost:8080') {
    this.baseUrl = baseUrl;
  }

  async makeRequest(endpoint, options = {}) {
    const { key, retryOnLimit = true, maxRetries = 3 } = options;
    
    for (let attempt = 0; attempt <= maxRetries; attempt++) {
      try {
        const response = await fetch(`${this.baseUrl}${endpoint}`, {
          method: 'GET',
          headers: {
            'X-Api-Key': key,
            'Content-Type': 'application/json'
          }
        });

        // Check rate limit headers
        const limit = response.headers.get('X-RateLimit-Limit');
        const remaining = response.headers.get('X-RateLimit-Remaining');
        const reset = response.headers.get('X-RateLimit-Reset');

        if (response.status === 429) {
          const retryAfter = response.headers.get('Retry-After') || 60;
          
          if (retryOnLimit && attempt < maxRetries) {
            console.log(`Rate limited. Retrying after ${retryAfter} seconds...`);
            await this.delay(retryAfter * 1000);
            continue;
          }
          
          throw new Error(`Rate limit exceeded. Retry after ${retryAfter} seconds.`);
        }

        const data = await response.json();
        return {
          data,
          rateLimit: {
            limit: parseInt(limit),
            remaining: parseInt(remaining),
            reset: parseInt(reset)
          }
        };
        
      } catch (error) {
        if (attempt === maxRetries) {
          throw error;
        }
        await this.delay(1000 * (attempt + 1)); // Exponential backoff
      }
    }
  }

  delay(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
  }

  // Health check
  async checkHealth() {
    try {
      const response = await fetch(`${this.baseUrl}/health`, {
        headers: {
          'Authorization': `Bearer ${this.getMonitoringToken()}`
        }
      });
      return await response.json();
    } catch (error) {
      console.error('Health check failed:', error);
      return null;
    }
  }

  getMonitoringToken() {
    // In a real app, this would come from secure storage
    return localStorage.getItem('monitoring_token') || 'test-token';
  }
}

// Usage in browser
const rateLimiter = new RateLimiterClient();

// Make API calls with rate limiting
async function fetchUserData(userId) {
  try {
    const result = await rateLimiter.makeRequest('/api/data', {
      key: `user:${userId}`
    });
    
    console.log('Data:', result.data);
    console.log('Rate limit info:', result.rateLimit);
    
    return result.data;
  } catch (error) {
    console.error('Request failed:', error.message);
    throw error;
  }
}

// Check system health
async function checkSystemHealth() {
  const health = await rateLimiter.checkHealth();
  if (health) {
    console.log('System status:', health.status);
    console.log('Performance grade:', health.performance?.performance_grade);
  }
}
```

---

## **🔧 Advanced Patterns**

### **Batch Rate Limiting**

```javascript
class BatchRateLimiter {
  constructor(baseUrl = 'http://localhost:8080') {
    this.baseUrl = baseUrl;
    this.pendingRequests = new Map();
    this.batchSize = 10;
    this.batchDelay = 100; // ms
  }

  async checkRateLimit(key, tokens = 1) {
    return new Promise((resolve, reject) => {
      if (!this.pendingRequests.has(key)) {
        this.pendingRequests.set(key, []);
      }
      
      this.pendingRequests.get(key).push({ tokens, resolve, reject });
      
      // Process batch when it reaches batch size or after delay
      if (this.pendingRequests.get(key).length >= this.batchSize) {
        this.processBatch(key);
      } else {
        setTimeout(() => this.processBatch(key), this.batchDelay);
      }
    });
  }

  async processBatch(key) {
    const requests = this.pendingRequests.get(key);
    if (!requests || requests.length === 0) return;

    this.pendingRequests.delete(key);

    try {
      // Send batch request to rate limiter
      const totalTokens = requests.reduce((sum, req) => sum + req.tokens, 0);
      
      const response = await fetch(`${this.baseUrl}/api/rate-limit`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-Api-Key': key
        },
        body: JSON.stringify({ key, tokens: totalTokens })
      });

      const allowed = response.status === 200;
      
      // Resolve all requests in the batch
      requests.forEach(req => {
        req.resolve({ allowed, tokens: req.tokens });
      });
      
    } catch (error) {
      // Reject all requests in the batch
      requests.forEach(req => {
        req.reject(error);
      });
    }
  }
}
```

### **Circuit Breaker Pattern**

```javascript
class RateLimiterWithCircuitBreaker {
  constructor(baseUrl = 'http://localhost:8080') {
    this.baseUrl = baseUrl;
    this.failureThreshold = 5;
    this.timeout = 60000; // 1 minute
    this.failures = 0;
    this.lastFailureTime = null;
    this.state = 'CLOSED'; // CLOSED, OPEN, HALF_OPEN
  }

  async checkRateLimit(key) {
    if (this.state === 'OPEN') {
      if (Date.now() - this.lastFailureTime > this.timeout) {
        this.state = 'HALF_OPEN';
      } else {
        throw new Error('Circuit breaker is OPEN');
      }
    }

    try {
      const response = await fetch(`${this.baseUrl}/api/rate-limit`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-Api-Key': key
        },
        body: JSON.stringify({ key, tokens: 1 })
      });

      if (this.state === 'HALF_OPEN') {
        this.state = 'CLOSED';
        this.failures = 0;
      }

      return response.status === 200;
      
    } catch (error) {
      this.failures++;
      this.lastFailureTime = Date.now();
      
      if (this.failures >= this.failureThreshold) {
        this.state = 'OPEN';
      }
      
      throw error;
    }
  }
}
```

---

## **📊 Monitoring Integration**

### **Health Monitoring**

```javascript
class RateLimiterMonitor {
  constructor(baseUrl = 'http://localhost:8080', token = 'test-token') {
    this.baseUrl = baseUrl;
    this.token = token;
    this.metrics = {
      requests: 0,
      allowed: 0,
      denied: 0,
      errors: 0
    };
  }

  async getHealth() {
    try {
      const response = await fetch(`${this.baseUrl}/health`, {
        headers: { 'Authorization': `Bearer ${this.token}` }
      });
      return await response.json();
    } catch (error) {
      console.error('Health check failed:', error);
      return null;
    }
  }

  async getMetrics() {
    try {
      const response = await fetch(`${this.baseUrl}/metrics`, {
        headers: { 'Authorization': `Bearer ${this.token}` }
      });
      return await response.json();
    } catch (error) {
      console.error('Metrics fetch failed:', error);
      return null;
    }
  }

  async getSkewInfo() {
    try {
      const response = await fetch(`${this.baseUrl}/skew`, {
        headers: { 'Authorization': `Bearer ${this.token}` }
      });
      return await response.json();
    } catch (error) {
      console.error('Skew info fetch failed:', error);
      return null;
    }
  }

  // Start monitoring loop
  startMonitoring(interval = 30000) {
    setInterval(async () => {
      const health = await this.getHealth();
      const metrics = await this.getMetrics();
      const skew = await this.getSkewInfo();

      console.log('=== Rate Limiter Status ===');
      console.log('Health:', health?.status);
      console.log('Performance Grade:', health?.performance?.performance_grade);
      console.log('Requests/sec:', metrics?.performance?.requests_per_second);
      console.log('Cache Hit Rate:', metrics?.cache?.hit_rate);
      console.log('Skew Detected:', skew?.skew_info?.DetectedSkew);
      console.log('========================');
    }, interval);
  }
}

// Usage
const monitor = new RateLimiterMonitor();
monitor.startMonitoring();
```

---

## **🚀 Getting Started**

### **1. Install Dependencies**
```bash
npm install express axios
# or
npm install fastify
```

### **2. Environment Setup**
```bash
export RATE_LIMITER_URL="http://localhost:8080"
export MONITORING_TOKEN="secure_monitoring_token_456"
```

### **3. Run the Rate Limiter**
```bash
# Start the rate limiter service
docker-compose up -d

# Or run locally
go run cmd/example/main.go
```

### **4. Test Integration**
```bash
# Test basic functionality
curl -X GET http://localhost:8080/health \
  -H "Authorization: Bearer secure_monitoring_token_456"

# Test rate limiting
curl -X GET http://localhost:8080/api/data \
  -H "X-Api-Key: user-123"
```

---

## **📚 Additional Resources**

- [**Express.js Documentation**](https://expressjs.com/)
- [**Fastify Documentation**](https://www.fastify.io/)
- [**Node.js HTTP Module**](https://nodejs.org/api/http.html)
- [**Fetch API**](https://developer.mozilla.org/en-US/docs/Web/API/Fetch_API)

---

## **🤝 Contributing**

Found an issue or want to improve these examples? Please submit a pull request!
