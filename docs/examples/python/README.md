# 🐍 **Python Integration Examples**

This guide shows how to integrate the Skew-Aware Rate Limiter with Python applications using various frameworks.

## **📋 Table of Contents**

- [**FastAPI Integration**](#fastapi-integration)
- [**Flask Integration**](#flask-integration)
- [**Django Integration**](#django-integration)
- [**AsyncIO Client**](#asyncio-client)
- [**Advanced Patterns**](#advanced-patterns)

---

## **⚡ FastAPI Integration**

### **Basic FastAPI Setup**

```python
from fastapi import FastAPI, HTTPException, Request, Depends
from fastapi.responses import JSONResponse
import httpx
import asyncio
from typing import Optional

app = FastAPI(title="Rate Limited API", version="1.0.0")

# Configuration
RATE_LIMITER_URL = "http://localhost:8080"
MONITORING_TOKEN = "secure_monitoring_token_456"

class RateLimiterClient:
    def __init__(self, base_url: str = RATE_LIMITER_URL):
        self.base_url = base_url
        self.client = httpx.AsyncClient(timeout=5.0)
    
    async def check_rate_limit(self, key: str, tokens: int = 1) -> dict:
        """Check rate limit for a given key"""
        try:
            response = await self.client.post(
                f"{self.base_url}/api/rate-limit",
                json={"key": key, "tokens": tokens},
                headers={"Content-Type": "application/json"}
            )
            
            return {
                "allowed": response.status_code == 200,
                "status_code": response.status_code,
                "headers": dict(response.headers),
                "data": response.json() if response.status_code == 200 else None
            }
        except httpx.RequestError as e:
            # Fail open if rate limiter is unavailable
            return {"allowed": True, "error": str(e)}
    
    async def get_health(self) -> Optional[dict]:
        """Get rate limiter health status"""
        try:
            response = await self.client.get(
                f"{self.base_url}/health",
                headers={"Authorization": f"Bearer {MONITORING_TOKEN}"}
            )
            return response.json()
        except httpx.RequestError:
            return None
    
    async def close(self):
        """Close the HTTP client"""
        await self.client.aclose()

# Global rate limiter client
rate_limiter = RateLimiterClient()

async def get_rate_limit_key(request: Request) -> str:
    """Generate rate limit key from request"""
    api_key = request.headers.get("X-API-Key")
    if api_key:
        return f"api:{api_key}"
    return f"ip:{request.client.host}"

async def rate_limit_dependency(request: Request):
    """Rate limiting dependency"""
    key = await get_rate_limit_key(request)
    result = await rate_limiter.check_rate_limit(key)
    
    if not result.get("allowed", True):
        raise HTTPException(
            status_code=429,
            detail={
                "error": "Rate limit exceeded",
                "message": "Too many requests. Please try again later.",
                "retry_after": result["headers"].get("Retry-After", 60)
            },
            headers={
                "Retry-After": str(result["headers"].get("Retry-After", 60)),
                "X-RateLimit-Limit": result["headers"].get("X-RateLimit-Limit", ""),
                "X-RateLimit-Remaining": result["headers"].get("X-RateLimit-Remaining", ""),
                "X-RateLimit-Reset": result["headers"].get("X-RateLimit-Reset", "")
            }
        )
    
    return result

# Health check endpoint
@app.get("/health")
async def health_check():
    """Application health check with rate limiter status"""
    rate_limiter_health = await rate_limiter.get_health()
    
    return {
        "status": "healthy",
        "rate_limiter": rate_limiter_health,
        "timestamp": "2025-09-24T18:33:08Z"
    }

# Rate limited endpoints
@app.get("/api/users")
async def get_users(rate_limit_result: dict = Depends(rate_limit_dependency)):
    """Get users with rate limiting"""
    return {"users": ["user1", "user2", "user3"]}

@app.get("/api/products")
async def get_products(rate_limit_result: dict = Depends(rate_limit_dependency)):
    """Get products with rate limiting"""
    return {"products": ["product1", "product2", "product3"]}

@app.post("/api/data")
async def create_data(
    request: Request,
    rate_limit_result: dict = Depends(rate_limit_dependency)
):
    """Create data with rate limiting"""
    data = await request.json()
    return {"message": "Data created successfully", "data": data}

# Startup and shutdown events
@app.on_event("startup")
async def startup():
    print("FastAPI application starting up...")

@app.on_event("shutdown")
async def shutdown():
    await rate_limiter.close()
    print("FastAPI application shutting down...")

if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8000)
```

### **Advanced FastAPI with Custom Middleware**

```python
from fastapi import FastAPI, Request, HTTPException
from fastapi.middleware.base import BaseHTTPMiddleware
from fastapi.responses import JSONResponse
import httpx
import asyncio
from typing import Dict, Any
import time

app = FastAPI()

class RateLimitMiddleware(BaseHTTPMiddleware):
    def __init__(self, app, rate_limiter_url: str = "http://localhost:8080"):
        super().__init__(app)
        self.rate_limiter_url = rate_limiter_url
        self.client = httpx.AsyncClient(timeout=5.0)
        self.cache: Dict[str, Dict[str, Any]] = {}
        self.cache_ttl = 60  # seconds
    
    def _generate_key(self, request: Request) -> str:
        """Generate rate limit key"""
        api_key = request.headers.get("X-API-Key")
        endpoint = request.url.path
        method = request.method
        
        if api_key:
            return f"user:{api_key}:{method}:{endpoint}"
        return f"ip:{request.client.host}:{method}:{endpoint}"
    
    def _is_cache_valid(self, key: str) -> bool:
        """Check if cached rate limit info is still valid"""
        if key not in self.cache:
            return False
        
        cache_time = self.cache[key].get("timestamp", 0)
        return time.time() - cache_time < self.cache_ttl
    
    async def dispatch(self, request: Request, call_next):
        # Skip rate limiting for health checks
        if request.url.path in ["/health", "/docs", "/openapi.json"]:
            return await call_next(request)
        
        key = self._generate_key(request)
        
        # Check cache first
        if self._is_cache_valid(key):
            cached_result = self.cache[key]["result"]
            if not cached_result.get("allowed", True):
                return JSONResponse(
                    status_code=429,
                    content={"error": "Rate limit exceeded (cached)"},
                    headers={
                        "Retry-After": "60",
                        "X-RateLimit-Limit": cached_result["headers"].get("X-RateLimit-Limit", ""),
                        "X-RateLimit-Remaining": cached_result["headers"].get("X-RateLimit-Remaining", ""),
                        "X-RateLimit-Reset": cached_result["headers"].get("X-RateLimit-Reset", "")
                    }
                )
        else:
            # Check rate limit
            try:
                response = await self.client.post(
                    f"{self.rate_limiter_url}/api/rate-limit",
                    json={"key": key, "tokens": 1},
                    headers={"Content-Type": "application/json"}
                )
                
                result = {
                    "allowed": response.status_code == 200,
                    "status_code": response.status_code,
                    "headers": dict(response.headers)
                }
                
                # Cache the result
                self.cache[key] = {
                    "result": result,
                    "timestamp": time.time()
                }
                
                if not result["allowed"]:
                    return JSONResponse(
                        status_code=429,
                        content={"error": "Rate limit exceeded"},
                        headers={
                            "Retry-After": result["headers"].get("Retry-After", "60"),
                            "X-RateLimit-Limit": result["headers"].get("X-RateLimit-Limit", ""),
                            "X-RateLimit-Remaining": result["headers"].get("X-RateLimit-Remaining", ""),
                            "X-RateLimit-Reset": result["headers"].get("X-RateLimit-Reset", "")
                        }
                    )
            
            except httpx.RequestError:
                # Fail open if rate limiter is unavailable
                pass
        
        # Process request
        response = await call_next(request)
        
        # Add rate limit headers to response
        if key in self.cache:
            cached_result = self.cache[key]["result"]
            response.headers["X-RateLimit-Limit"] = cached_result["headers"].get("X-RateLimit-Limit", "")
            response.headers["X-RateLimit-Remaining"] = cached_result["headers"].get("X-RateLimit-Remaining", "")
            response.headers["X-RateLimit-Reset"] = cached_result["headers"].get("X-RateLimit-Reset", "")
        
        return response

# Add rate limiting middleware
app.add_middleware(RateLimitMiddleware)

@app.get("/api/users")
async def get_users():
    return {"users": ["user1", "user2", "user3"]}

@app.get("/api/products")
async def get_products():
    return {"products": ["product1", "product2", "product3"]}

if __name__ == "__main__":
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8000)
```

---

## **🌶️ Flask Integration**

### **Flask with Rate Limiting**

```python
from flask import Flask, request, jsonify, g
import requests
import time
from functools import wraps

app = Flask(__name__)

# Configuration
RATE_LIMITER_URL = "http://localhost:8080"
MONITORING_TOKEN = "secure_monitoring_token_456"

class RateLimiterClient:
    def __init__(self, base_url: str = RATE_LIMITER_URL):
        self.base_url = base_url
        self.session = requests.Session()
        self.session.timeout = 5.0
    
    def check_rate_limit(self, key: str, tokens: int = 1) -> dict:
        """Check rate limit for a given key"""
        try:
            response = self.session.post(
                f"{self.base_url}/api/rate-limit",
                json={"key": key, "tokens": tokens},
                headers={"Content-Type": "application/json"}
            )
            
            return {
                "allowed": response.status_code == 200,
                "status_code": response.status_code,
                "headers": dict(response.headers),
                "data": response.json() if response.status_code == 200 else None
            }
        except requests.RequestException as e:
            # Fail open if rate limiter is unavailable
            return {"allowed": True, "error": str(e)}
    
    def get_health(self) -> dict:
        """Get rate limiter health status"""
        try:
            response = self.session.get(
                f"{self.base_url}/health",
                headers={"Authorization": f"Bearer {MONITORING_TOKEN}"}
            )
            return response.json()
        except requests.RequestException:
            return {"status": "unavailable"}

# Global rate limiter client
rate_limiter = RateLimiterClient()

def generate_rate_limit_key():
    """Generate rate limit key from request"""
    api_key = request.headers.get("X-API-Key")
    if api_key:
        return f"api:{api_key}"
    return f"ip:{request.remote_addr}"

def rate_limit(f):
    """Decorator for rate limiting endpoints"""
    @wraps(f)
    def decorated_function(*args, **kwargs):
        key = generate_rate_limit_key()
        result = rate_limiter.check_rate_limit(key)
        
        if not result.get("allowed", True):
            return jsonify({
                "error": "Rate limit exceeded",
                "message": "Too many requests. Please try again later.",
                "retry_after": result["headers"].get("Retry-After", 60)
            }), 429
        
        # Store rate limit info in g for response headers
        g.rate_limit_info = result
        
        return f(*args, **kwargs)
    
    return decorated_function

@app.after_request
def add_rate_limit_headers(response):
    """Add rate limit headers to all responses"""
    if hasattr(g, 'rate_limit_info'):
        headers = g.rate_limit_info.get("headers", {})
        response.headers["X-RateLimit-Limit"] = headers.get("X-RateLimit-Limit", "")
        response.headers["X-RateLimit-Remaining"] = headers.get("X-RateLimit-Remaining", "")
        response.headers["X-RateLimit-Reset"] = headers.get("X-RateLimit-Reset", "")
    
    return response

@app.route("/health")
def health_check():
    """Application health check"""
    rate_limiter_health = rate_limiter.get_health()
    
    return jsonify({
        "status": "healthy",
        "rate_limiter": rate_limiter_health,
        "timestamp": "2025-09-24T18:33:08Z"
    })

@app.route("/api/users")
@rate_limit
def get_users():
    """Get users with rate limiting"""
    return jsonify({"users": ["user1", "user2", "user3"]})

@app.route("/api/products")
@rate_limit
def get_products():
    """Get products with rate limiting"""
    return jsonify({"products": ["product1", "product2", "product3"]})

@app.route("/api/data", methods=["POST"])
@rate_limit
def create_data():
    """Create data with rate limiting"""
    data = request.get_json()
    return jsonify({"message": "Data created successfully", "data": data})

if __name__ == "__main__":
    app.run(host="0.0.0.0", port=8000, debug=True)
```

---

## **🎯 Django Integration**

### **Django Middleware**

```python
# middleware.py
import requests
import time
from django.http import JsonResponse
from django.utils.deprecation import MiddlewareMixin

class RateLimitMiddleware(MiddlewareMixin):
    def __init__(self, get_response):
        self.get_response = get_response
        self.rate_limiter_url = "http://localhost:8080"
        self.session = requests.Session()
        self.session.timeout = 5.0
        super().__init__(get_response)
    
    def generate_key(self, request) -> str:
        """Generate rate limit key"""
        api_key = request.headers.get("X-API-Key")
        endpoint = request.path
        method = request.method
        
        if api_key:
            return f"user:{api_key}:{method}:{endpoint}"
        return f"ip:{request.META.get('REMOTE_ADDR')}:{method}:{endpoint}"
    
    def check_rate_limit(self, key: str) -> dict:
        """Check rate limit"""
        try:
            response = self.session.post(
                f"{self.rate_limiter_url}/api/rate-limit",
                json={"key": key, "tokens": 1},
                headers={"Content-Type": "application/json"}
            )
            
            return {
                "allowed": response.status_code == 200,
                "status_code": response.status_code,
                "headers": dict(response.headers)
            }
        except requests.RequestException:
            # Fail open if rate limiter is unavailable
            return {"allowed": True}
    
    def process_request(self, request):
        # Skip rate limiting for certain paths
        if request.path.startswith(('/admin/', '/static/', '/media/')):
            return None
        
        key = self.generate_key(request)
        result = self.check_rate_limit(key)
        
        if not result.get("allowed", True):
            response = JsonResponse({
                "error": "Rate limit exceeded",
                "message": "Too many requests. Please try again later.",
                "retry_after": result["headers"].get("Retry-After", 60)
            }, status=429)
            
            # Add rate limit headers
            headers = result.get("headers", {})
            response["Retry-After"] = headers.get("Retry-After", "60")
            response["X-RateLimit-Limit"] = headers.get("X-RateLimit-Limit", "")
            response["X-RateLimit-Remaining"] = headers.get("X-RateLimit-Remaining", "")
            response["X-RateLimit-Reset"] = headers.get("X-RateLimit-Reset", "")
            
            return response
        
        # Store rate limit info for response headers
        request.rate_limit_info = result
        
        return None
    
    def process_response(self, request, response):
        # Add rate limit headers to response
        if hasattr(request, 'rate_limit_info'):
            headers = request.rate_limit_info.get("headers", {})
            response["X-RateLimit-Limit"] = headers.get("X-RateLimit-Limit", "")
            response["X-RateLimit-Remaining"] = headers.get("X-RateLimit-Remaining", "")
            response["X-RateLimit-Reset"] = headers.get("X-RateLimit-Reset", "")
        
        return response
```

### **Django Settings**

```python
# settings.py
MIDDLEWARE = [
    'django.middleware.security.SecurityMiddleware',
    'django.contrib.sessions.middleware.SessionMiddleware',
    'django.middleware.common.CommonMiddleware',
    'django.middleware.csrf.CsrfViewMiddleware',
    'django.contrib.auth.middleware.AuthenticationMiddleware',
    'django.contrib.messages.middleware.MessageMiddleware',
    'django.middleware.clickjacking.XFrameOptionsMiddleware',
    'myapp.middleware.RateLimitMiddleware',  # Add rate limiting middleware
]

# Rate limiter configuration
RATE_LIMITER_URL = "http://localhost:8080"
MONITORING_TOKEN = "secure_monitoring_token_456"
```

### **Django Views**

```python
# views.py
from django.http import JsonResponse
from django.views.decorators.csrf import csrf_exempt
from django.views.decorators.http import require_http_methods
import json

def health_check(request):
    """Health check endpoint"""
    return JsonResponse({
        "status": "healthy",
        "timestamp": "2025-09-24T18:33:08Z"
    })

@require_http_methods(["GET"])
def get_users(request):
    """Get users endpoint"""
    return JsonResponse({"users": ["user1", "user2", "user3"]})

@require_http_methods(["GET"])
def get_products(request):
    """Get products endpoint"""
    return JsonResponse({"products": ["product1", "product2", "product3"]})

@csrf_exempt
@require_http_methods(["POST"])
def create_data(request):
    """Create data endpoint"""
    try:
        data = json.loads(request.body)
        return JsonResponse({"message": "Data created successfully", "data": data})
    except json.JSONDecodeError:
        return JsonResponse({"error": "Invalid JSON"}, status=400)
```

---

## **⚡ AsyncIO Client**

### **Async Rate Limiter Client**

```python
import asyncio
import aiohttp
import time
from typing import Dict, Optional, Any
from dataclasses import dataclass

@dataclass
class RateLimitResult:
    allowed: bool
    limit: int
    remaining: int
    reset: int
    retry_after: Optional[int] = None

class AsyncRateLimiterClient:
    def __init__(self, base_url: str = "http://localhost:8080"):
        self.base_url = base_url
        self.session: Optional[aiohttp.ClientSession] = None
        self.cache: Dict[str, Dict[str, Any]] = {}
        self.cache_ttl = 60  # seconds
    
    async def __aenter__(self):
        self.session = aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=5.0))
        return self
    
    async def __aexit__(self, exc_type, exc_val, exc_tb):
        if self.session:
            await self.session.close()
    
    def _is_cache_valid(self, key: str) -> bool:
        """Check if cached rate limit info is still valid"""
        if key not in self.cache:
            return False
        
        cache_time = self.cache[key].get("timestamp", 0)
        return time.time() - cache_time < self.cache_ttl
    
    async def check_rate_limit(self, key: str, tokens: int = 1) -> RateLimitResult:
        """Check rate limit for a given key"""
        # Check cache first
        if self._is_cache_valid(key):
            cached_result = self.cache[key]["result"]
            return RateLimitResult(
                allowed=cached_result["allowed"],
                limit=cached_result.get("limit", 0),
                remaining=cached_result.get("remaining", 0),
                reset=cached_result.get("reset", 0),
                retry_after=cached_result.get("retry_after")
            )
        
        try:
            async with self.session.post(
                f"{self.base_url}/api/rate-limit",
                json={"key": key, "tokens": tokens},
                headers={"Content-Type": "application/json"}
            ) as response:
                
                headers = response.headers
                allowed = response.status == 200
                
                result = RateLimitResult(
                    allowed=allowed,
                    limit=int(headers.get("X-RateLimit-Limit", 0)),
                    remaining=int(headers.get("X-RateLimit-Remaining", 0)),
                    reset=int(headers.get("X-RateLimit-Reset", 0)),
                    retry_after=int(headers.get("Retry-After", 0)) if headers.get("Retry-After") else None
                )
                
                # Cache the result
                self.cache[key] = {
                    "result": {
                        "allowed": result.allowed,
                        "limit": result.limit,
                        "remaining": result.remaining,
                        "reset": result.reset,
                        "retry_after": result.retry_after
                    },
                    "timestamp": time.time()
                }
                
                return result
                
        except asyncio.TimeoutError:
            # Fail open if rate limiter is unavailable
            return RateLimitResult(allowed=True, limit=0, remaining=0, reset=0)
        except Exception as e:
            print(f"Rate limiter error: {e}")
            return RateLimitResult(allowed=True, limit=0, remaining=0, reset=0)
    
    async def get_health(self) -> Optional[Dict[str, Any]]:
        """Get rate limiter health status"""
        try:
            async with self.session.get(
                f"{self.base_url}/health",
                headers={"Authorization": "Bearer secure_monitoring_token_456"}
            ) as response:
                return await response.json()
        except Exception as e:
            print(f"Health check failed: {e}")
            return None
    
    async def get_metrics(self) -> Optional[Dict[str, Any]]:
        """Get rate limiter metrics"""
        try:
            async with self.session.get(
                f"{self.base_url}/metrics",
                headers={"Authorization": "Bearer secure_monitoring_token_456"}
            ) as response:
                return await response.json()
        except Exception as e:
            print(f"Metrics fetch failed: {e}")
            return None

# Usage example
async def main():
    async with AsyncRateLimiterClient() as rate_limiter:
        # Check rate limit
        result = await rate_limiter.check_rate_limit("user:123")
        
        if result.allowed:
            print(f"Request allowed. Remaining: {result.remaining}/{result.limit}")
        else:
            print(f"Rate limited. Retry after {result.retry_after} seconds")
        
        # Get health status
        health = await rate_limiter.get_health()
        if health:
            print(f"Rate limiter status: {health.get('status')}")
            print(f"Performance grade: {health.get('performance', {}).get('performance_grade')}")
        
        # Get metrics
        metrics = await rate_limiter.get_metrics()
        if metrics:
            print(f"Total requests: {metrics.get('metrics', {}).get('TotalRequests')}")
            print(f"Cache hit rate: {metrics.get('cache', {}).get('hit_rate')}")

if __name__ == "__main__":
    asyncio.run(main())
```

---

## **🔧 Advanced Patterns**

### **Batch Rate Limiting**

```python
import asyncio
from typing import List, Dict, Any

class BatchRateLimiter:
    def __init__(self, base_url: str = "http://localhost:8080"):
        self.base_url = base_url
        self.batch_size = 10
        self.batch_delay = 0.1  # seconds
        self.pending_requests: Dict[str, List] = {}
    
    async def check_rate_limit(self, key: str, tokens: int = 1) -> bool:
        """Check rate limit with batching"""
        if key not in self.pending_requests:
            self.pending_requests[key] = []
        
        future = asyncio.Future()
        self.pending_requests[key].append({
            "tokens": tokens,
            "future": future
        })
        
        # Process batch when it reaches batch size
        if len(self.pending_requests[key]) >= self.batch_size:
            await self._process_batch(key)
        
        return await future
    
    async def _process_batch(self, key: str):
        """Process a batch of rate limit requests"""
        requests = self.pending_requests.pop(key, [])
        if not requests:
            return
        
        total_tokens = sum(req["tokens"] for req in requests)
        
        try:
            async with aiohttp.ClientSession() as session:
                async with session.post(
                    f"{self.base_url}/api/rate-limit",
                    json={"key": key, "tokens": total_tokens},
                    headers={"Content-Type": "application/json"}
                ) as response:
                    allowed = response.status == 200
                    
                    # Resolve all futures in the batch
                    for req in requests:
                        req["future"].set_result(allowed)
        
        except Exception as e:
            # Fail open - resolve all futures as allowed
            for req in requests:
                req["future"].set_result(True)
    
    async def flush_pending(self):
        """Flush all pending requests"""
        for key in list(self.pending_requests.keys()):
            await self._process_batch(key)
```

### **Circuit Breaker Pattern**

```python
from enum import Enum
import time
from typing import Optional

class CircuitState(Enum):
    CLOSED = "CLOSED"
    OPEN = "OPEN"
    HALF_OPEN = "HALF_OPEN"

class CircuitBreaker:
    def __init__(self, failure_threshold: int = 5, timeout: int = 60):
        self.failure_threshold = failure_threshold
        self.timeout = timeout
        self.failures = 0
        self.last_failure_time: Optional[float] = None
        self.state = CircuitState.CLOSED
    
    def can_execute(self) -> bool:
        """Check if request can be executed"""
        if self.state == CircuitState.OPEN:
            if time.time() - self.last_failure_time > self.timeout:
                self.state = CircuitState.HALF_OPEN
            else:
                return False
        
        return True
    
    def on_success(self):
        """Handle successful request"""
        if self.state == CircuitState.HALF_OPEN:
            self.state = CircuitState.CLOSED
            self.failures = 0
    
    def on_failure(self):
        """Handle failed request"""
        self.failures += 1
        self.last_failure_time = time.time()
        
        if self.failures >= self.failure_threshold:
            self.state = CircuitState.OPEN

class RateLimiterWithCircuitBreaker:
    def __init__(self, base_url: str = "http://localhost:8080"):
        self.base_url = base_url
        self.circuit_breaker = CircuitBreaker()
        self.session: Optional[aiohttp.ClientSession] = None
    
    async def __aenter__(self):
        self.session = aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=5.0))
        return self
    
    async def __aexit__(self, exc_type, exc_val, exc_tb):
        if self.session:
            await self.session.close()
    
    async def check_rate_limit(self, key: str) -> bool:
        """Check rate limit with circuit breaker"""
        if not self.circuit_breaker.can_execute():
            raise Exception("Circuit breaker is OPEN")
        
        try:
            async with self.session.post(
                f"{self.base_url}/api/rate-limit",
                json={"key": key, "tokens": 1},
                headers={"Content-Type": "application/json"}
            ) as response:
                
                if response.status == 200:
                    self.circuit_breaker.on_success()
                    return True
                else:
                    self.circuit_breaker.on_failure()
                    return False
        
        except Exception as e:
            self.circuit_breaker.on_failure()
            raise e
```

---

## **📊 Monitoring Integration**

### **Health Monitoring**

```python
import asyncio
import aiohttp
from typing import Dict, Any
import json

class RateLimiterMonitor:
    def __init__(self, base_url: str = "http://localhost:8080", token: str = "secure_monitoring_token_456"):
        self.base_url = base_url
        self.token = token
        self.session: Optional[aiohttp.ClientSession] = None
    
    async def __aenter__(self):
        self.session = aiohttp.ClientSession(timeout=aiohttp.ClientTimeout(total=5.0))
        return self
    
    async def __aexit__(self, exc_type, exc_val, exc_tb):
        if self.session:
            await self.session.close()
    
    async def get_health(self) -> Optional[Dict[str, Any]]:
        """Get rate limiter health status"""
        try:
            async with self.session.get(
                f"{self.base_url}/health",
                headers={"Authorization": f"Bearer {self.token}"}
            ) as response:
                return await response.json()
        except Exception as e:
            print(f"Health check failed: {e}")
            return None
    
    async def get_metrics(self) -> Optional[Dict[str, Any]]:
        """Get rate limiter metrics"""
        try:
            async with self.session.get(
                f"{self.base_url}/metrics",
                headers={"Authorization": f"Bearer {self.token}"}
            ) as response:
                return await response.json()
        except Exception as e:
            print(f"Metrics fetch failed: {e}")
            return None
    
    async def get_skew_info(self) -> Optional[Dict[str, Any]]:
        """Get clock skew information"""
        try:
            async with self.session.get(
                f"{self.base_url}/skew",
                headers={"Authorization": f"Bearer {self.token}"}
            ) as response:
                return await response.json()
        except Exception as e:
            print(f"Skew info fetch failed: {e}")
            return None
    
    async def start_monitoring(self, interval: int = 30):
        """Start monitoring loop"""
        while True:
            try:
                health = await self.get_health()
                metrics = await self.get_metrics()
                skew = await self.get_skew_info()
                
                print("=== Rate Limiter Status ===")
                if health:
                    print(f"Health: {health.get('status')}")
                    print(f"Performance Grade: {health.get('performance', {}).get('performance_grade')}")
                
                if metrics:
                    print(f"Requests/sec: {metrics.get('performance', {}).get('requests_per_second')}")
                    print(f"Cache Hit Rate: {metrics.get('cache', {}).get('hit_rate')}")
                    print(f"Error Rate: {metrics.get('performance', {}).get('error_rate')}")
                
                if skew:
                    print(f"Skew Detected: {skew.get('skew_info', {}).get('DetectedSkew')}")
                    print(f"Conservative Mode: {skew.get('conservative_mode')}")
                
                print("=========================")
                
            except Exception as e:
                print(f"Monitoring error: {e}")
            
            await asyncio.sleep(interval)

# Usage
async def main():
    async with RateLimiterMonitor() as monitor:
        await monitor.start_monitoring(interval=30)

if __name__ == "__main__":
    asyncio.run(main())
```

---

## **🚀 Getting Started**

### **1. Install Dependencies**
```bash
# For FastAPI
pip install fastapi uvicorn httpx

# For Flask
pip install flask requests

# For Django
pip install django requests

# For AsyncIO
pip install aiohttp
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
# Test FastAPI
uvicorn main:app --reload --port 8000

# Test Flask
python app.py

# Test Django
python manage.py runserver
```

---

## **📚 Additional Resources**

- [**FastAPI Documentation**](https://fastapi.tiangolo.com/)
- [**Flask Documentation**](https://flask.palletsprojects.com/)
- [**Django Documentation**](https://docs.djangoproject.com/)
- [**AsyncIO Documentation**](https://docs.python.org/3/library/asyncio.html)
- [**aiohttp Documentation**](https://docs.aiohttp.org/)

---

## **🤝 Contributing**

Found an issue or want to improve these examples? Please submit a pull request!
