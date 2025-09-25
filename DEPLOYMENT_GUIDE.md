# 🚀 **Production Deployment Guide**

## **Overview**

This guide covers deploying the **skew-aware rate limiter** in production environments using Docker, Kubernetes, and various cloud platforms.

---

## **📋 Prerequisites**

### **System Requirements**
- **Go 1.21+** (for building)
- **Docker** (for containerization)
- **Kubernetes** (for orchestration)
- **Redis 6.0+** (for data storage)
- **Load Balancer** (for high availability)

### **Infrastructure Requirements**
- **CPU**: 2+ cores recommended
- **RAM**: 4GB+ recommended
- **Storage**: 10GB+ for logs and data
- **Network**: Low-latency Redis connection

---

## **🔧 Deployment Options**

### **Option 1: Docker Compose (Development/Testing)**

#### **1.1 Quick Start**
```bash
# Clone the repository
git clone <your-repo>
cd rl-prod

# Copy environment configuration
cp env.example .env

# Start services
docker-compose up -d

# Check status
docker-compose ps
```

#### **1.2 Environment Configuration**
```bash
# .env file
REDIS_ADDR=redis:6379
REDIS_PASSWORD=your_secure_password
REDIS_USE_TLS=false
MONITORING_AUTH_TOKEN=your_monitoring_token

# Rate Limiter Configuration
RL_LIMIT=1000
RL_BURST=100
RL_REFILL_RATE=100.0
RL_ENABLE_SKEW_DETECTION=true
RL_CONSERVATIVE_MODE=true
```

#### **1.3 Health Checks**
```bash
# Check Redis connectivity
docker-compose exec redis redis-cli ping

# Check rate limiter health
curl -H "Authorization: Bearer your_monitoring_token" \
     http://localhost:8080/health

# Check metrics
curl -H "Authorization: Bearer your_monitoring_token" \
     http://localhost:8080/metrics
```

---

### **Option 2: Kubernetes (Production)**

#### **2.1 Create Kubernetes Manifests**

**`k8s/namespace.yaml`**
```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: rate-limiter
  labels:
    name: rate-limiter
```

**`k8s/redis-deployment.yaml`**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: redis
  namespace: rate-limiter
spec:
  replicas: 1
  selector:
    matchLabels:
      app: redis
  template:
    metadata:
      labels:
        app: redis
    spec:
      containers:
      - name: redis
        image: redis:7-alpine
        ports:
        - containerPort: 6379
        env:
        - name: REDIS_PASSWORD
          valueFrom:
            secretKeyRef:
              name: redis-secret
              key: password
        command: ["redis-server", "--requirepass", "$(REDIS_PASSWORD)"]
        resources:
          requests:
            memory: "256Mi"
            cpu: "250m"
          limits:
            memory: "512Mi"
            cpu: "500m"
        livenessProbe:
          tcpSocket:
            port: 6379
          initialDelaySeconds: 30
          periodSeconds: 10
        readinessProbe:
          exec:
            command:
            - redis-cli
            - --no-auth-warning
            - -a
            - $(REDIS_PASSWORD)
            - ping
          initialDelaySeconds: 5
          periodSeconds: 5
---
apiVersion: v1
kind: Service
metadata:
  name: redis-service
  namespace: rate-limiter
spec:
  selector:
    app: redis
  ports:
  - port: 6379
    targetPort: 6379
  type: ClusterIP
```

**`k8s/rate-limiter-deployment.yaml`**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: rate-limiter
  namespace: rate-limiter
spec:
  replicas: 3
  selector:
    matchLabels:
      app: rate-limiter
  template:
    metadata:
      labels:
        app: rate-limiter
    spec:
      containers:
      - name: rate-limiter
        image: your-registry/rate-limiter:latest
        ports:
        - containerPort: 8080
        env:
        - name: REDIS_ADDR
          value: "redis-service:6379"
        - name: REDIS_PASSWORD
          valueFrom:
            secretKeyRef:
              name: redis-secret
              key: password
        - name: MONITORING_AUTH_TOKEN
          valueFrom:
            secretKeyRef:
              name: rate-limiter-secret
              key: monitoring-token
        - name: RL_LIMIT
          value: "1000"
        - name: RL_BURST
          value: "100"
        - name: RL_REFILL_RATE
          value: "100.0"
        - name: RL_ENABLE_SKEW_DETECTION
          value: "true"
        - name: RL_CONSERVATIVE_MODE
          value: "true"
        resources:
          requests:
            memory: "512Mi"
            cpu: "500m"
          limits:
            memory: "1Gi"
            cpu: "1000m"
        livenessProbe:
          httpGet:
            path: /health
            port: 8080
            httpHeaders:
            - name: Authorization
              value: "Bearer $(MONITORING_AUTH_TOKEN)"
          initialDelaySeconds: 30
          periodSeconds: 10
        readinessProbe:
          httpGet:
            path: /health
            port: 8080
            httpHeaders:
            - name: Authorization
              value: "Bearer $(MONITORING_AUTH_TOKEN)"
          initialDelaySeconds: 5
          periodSeconds: 5
---
apiVersion: v1
kind: Service
metadata:
  name: rate-limiter-service
  namespace: rate-limiter
spec:
  selector:
    app: rate-limiter
  ports:
  - port: 8080
    targetPort: 8080
  type: LoadBalancer
```

**`k8s/secrets.yaml`**
```yaml
apiVersion: v1
kind: Secret
metadata:
  name: redis-secret
  namespace: rate-limiter
type: Opaque
data:
  password: <base64-encoded-password>

---
apiVersion: v1
kind: Secret
metadata:
  name: rate-limiter-secret
  namespace: rate-limiter
type: Opaque
data:
  monitoring-token: <base64-encoded-monitoring-token>
```

**`k8s/hpa.yaml`** (Horizontal Pod Autoscaler)
```yaml
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: rate-limiter-hpa
  namespace: rate-limiter
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: rate-limiter
  minReplicas: 3
  maxReplicas: 10
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 70
  - type: Resource
    resource:
      name: memory
      target:
        type: Utilization
        averageUtilization: 80
```

#### **2.2 Deploy to Kubernetes**
```bash
# Create namespace
kubectl apply -f k8s/namespace.yaml

# Create secrets
kubectl create secret generic redis-secret \
  --from-literal=password=your_secure_password \
  --namespace=rate-limiter

kubectl create secret generic rate-limiter-secret \
  --from-literal=monitoring-token=your_monitoring_token \
  --namespace=rate-limiter

# Deploy Redis
kubectl apply -f k8s/redis-deployment.yaml

# Deploy Rate Limiter
kubectl apply -f k8s/rate-limiter-deployment.yaml

# Deploy HPA
kubectl apply -f k8s/hpa.yaml

# Check deployment status
kubectl get pods -n rate-limiter
kubectl get services -n rate-limiter
```

---

### **Option 3: Cloud Platform Deployment**

#### **3.1 AWS EKS Deployment**

**`aws/eks-cluster.yaml`**
```yaml
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: rate-limiter-cluster
  region: us-west-2

nodeGroups:
  - name: rate-limiter-nodes
    instanceType: t3.medium
    desiredCapacity: 3
    minSize: 2
    maxSize: 10
    ssh:
      allow: true
      publicKeyName: your-key-pair

addons:
  - name: vpc-cni
  - name: coredns
  - name: kube-proxy
  - name: aws-ebs-csi-driver
```

**Deploy to EKS:**
```bash
# Create EKS cluster
eksctl create cluster -f aws/eks-cluster.yaml

# Deploy application
kubectl apply -f k8s/

# Create load balancer
kubectl expose deployment rate-limiter \
  --type=LoadBalancer \
  --port=80 \
  --target-port=8080 \
  --namespace=rate-limiter
```

#### **3.2 Google GKE Deployment**

**`gcp/gke-cluster.yaml`**
```yaml
apiVersion: container.cnrm.cloud.google.com/v1beta1
kind: ContainerCluster
metadata:
  name: rate-limiter-cluster
  namespace: default
spec:
  location: us-central1
  initialNodeCount: 3
  nodeConfig:
    machineType: e2-medium
    diskSizeGb: 20
    diskType: pd-standard
  networkRef:
    name: rate-limiter-network
  subnetworkRef:
    name: rate-limiter-subnet
```

#### **3.3 Azure AKS Deployment**

**`azure/aks-cluster.yaml`**
```yaml
apiVersion: containerservice.azure.com/v1api20230201
kind: ManagedCluster
metadata:
  name: rate-limiter-cluster
  namespace: default
spec:
  location: East US
  properties:
    kubernetesVersion: "1.28"
    agentPoolProfiles:
    - name: agentpool
      count: 3
      vmSize: Standard_B2s
      osType: Linux
      mode: System
```

---

## **🔐 Security Configuration**

### **4.1 Redis Security**
```bash
# Enable Redis AUTH
REDIS_PASSWORD=your_very_secure_password

# Enable Redis TLS
REDIS_USE_TLS=true
REDIS_TLS_CERT_FILE=/path/to/cert.pem
REDIS_TLS_KEY_FILE=/path/to/key.pem
REDIS_TLS_CA_FILE=/path/to/ca.pem

# Redis ACL (Redis 6.0+)
user default off
user rate-limiter on +@all ~* &* >your_secure_password
```

### **4.2 Application Security**
```bash
# Monitoring endpoint authentication
MONITORING_AUTH_TOKEN=your_very_secure_monitoring_token

# Input validation
RL_ENABLE_INPUT_VALIDATION=true
RL_MAX_KEY_LENGTH=255
RL_MAX_TOKEN_COUNT=10000

# Circuit breaker
RL_CIRCUIT_BREAKER_ENABLED=true
RL_CIRCUIT_BREAKER_FAILURE_THRESHOLD=5
RL_CIRCUIT_BREAKER_TIMEOUT=30s
```

---

## **📊 Monitoring & Observability**

### **5.1 Prometheus Integration**

**`monitoring/prometheus-config.yaml`**
```yaml
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'rate-limiter'
    static_configs:
      - targets: ['rate-limiter-service:8080']
    metrics_path: /metrics
    scheme: http
    basic_auth:
      username: monitoring
      password: your_monitoring_token
```

### **5.2 Grafana Dashboard**

**`monitoring/grafana-dashboard.json`**
```json
{
  "dashboard": {
    "title": "Rate Limiter Dashboard",
    "panels": [
      {
        "title": "Request Rate",
        "type": "graph",
        "targets": [
          {
            "expr": "rate(rate_limiter_requests_total[5m])",
            "legendFormat": "Requests/sec"
          }
        ]
      },
      {
        "title": "Cache Hit Rate",
        "type": "stat",
        "targets": [
          {
            "expr": "rate_limiter_cache_hit_rate",
            "legendFormat": "Cache Hit Rate"
          }
        ]
      },
      {
        "title": "Circuit Breaker Status",
        "type": "stat",
        "targets": [
          {
            "expr": "rate_limiter_circuit_breaker_state",
            "legendFormat": "Circuit Breaker State"
          }
        ]
      }
    ]
  }
}
```

### **5.3 Alerting Rules**

**`monitoring/alerting-rules.yaml`**
```yaml
groups:
  - name: rate-limiter
    rules:
      - alert: HighErrorRate
        expr: rate(rate_limiter_errors_total[5m]) > 0.1
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: "High error rate detected"
          
      - alert: CircuitBreakerOpen
        expr: rate_limiter_circuit_breaker_state == 1
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Circuit breaker is open"
          
      - alert: LowCacheHitRate
        expr: rate_limiter_cache_hit_rate < 0.8
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Cache hit rate is low"
```

---

## **🚀 Deployment Commands**

### **6.1 Build and Deploy**
```bash
# Build Docker image
docker build -t your-registry/rate-limiter:latest .

# Push to registry
docker push your-registry/rate-limiter:latest

# Deploy to Kubernetes
kubectl apply -f k8s/

# Check deployment
kubectl get pods -n rate-limiter
kubectl logs -f deployment/rate-limiter -n rate-limiter
```

### **6.2 Health Checks**
```bash
# Check application health
curl -H "Authorization: Bearer $MONITORING_TOKEN" \
     http://rate-limiter-service:8080/health

# Check metrics
curl -H "Authorization: Bearer $MONITORING_TOKEN" \
     http://rate-limiter-service:8080/metrics

# Check skew information
curl -H "Authorization: Bearer $MONITORING_TOKEN" \
     http://rate-limiter-service:8080/skew
```

### **6.3 Scaling**
```bash
# Scale horizontally
kubectl scale deployment rate-limiter --replicas=5 -n rate-limiter

# Check HPA status
kubectl get hpa -n rate-limiter

# Update resource limits
kubectl patch deployment rate-limiter -n rate-limiter -p '{"spec":{"template":{"spec":{"containers":[{"name":"rate-limiter","resources":{"limits":{"memory":"2Gi","cpu":"2000m"}}}]}}}}'
```

---

## **🔧 Troubleshooting**

### **7.1 Common Issues**

**Redis Connection Issues:**
```bash
# Check Redis connectivity
kubectl exec -it deployment/redis -n rate-limiter -- redis-cli ping

# Check Redis logs
kubectl logs deployment/redis -n rate-limiter
```

**Rate Limiter Issues:**
```bash
# Check application logs
kubectl logs deployment/rate-limiter -n rate-limiter

# Check configuration
kubectl describe deployment rate-limiter -n rate-limiter

# Check secrets
kubectl get secrets -n rate-limiter
```

**Performance Issues:**
```bash
# Check resource usage
kubectl top pods -n rate-limiter

# Check HPA status
kubectl describe hpa rate-limiter-hpa -n rate-limiter

# Check metrics
curl -H "Authorization: Bearer $MONITORING_TOKEN" \
     http://rate-limiter-service:8080/metrics
```

### **7.2 Debugging Commands**
```bash
# Get detailed pod information
kubectl describe pod <pod-name> -n rate-limiter

# Check events
kubectl get events -n rate-limiter --sort-by='.lastTimestamp'

# Port forward for local testing
kubectl port-forward service/rate-limiter-service 8080:8080 -n rate-limiter
```

---

## **📈 Performance Tuning**

### **8.1 Redis Optimization**
```bash
# Redis configuration
maxmemory 2gb
maxmemory-policy allkeys-lru
tcp-keepalive 60
timeout 300
```

### **8.2 Application Optimization**
```bash
# Environment variables
GOGC=100
GOMAXPROCS=4
RL_CACHE_SIZE=10000
RL_CACHE_TTL=30s
RL_BATCH_SIZE=100
```

### **8.3 Kubernetes Optimization**
```yaml
# Resource requests and limits
resources:
  requests:
    memory: "512Mi"
    cpu: "500m"
  limits:
    memory: "2Gi"
    cpu: "2000m"

# Node affinity
affinity:
  nodeAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      nodeSelectorTerms:
      - matchExpressions:
        - key: node-type
          operator: In
          values:
          - high-performance
```

---

## **🎯 Production Checklist**

### **✅ Pre-Deployment**
- [ ] Redis cluster configured with authentication
- [ ] TLS certificates generated and configured
- [ ] Monitoring tokens generated and secured
- [ ] Resource limits configured
- [ ] Health checks configured
- [ ] Backup strategy implemented

### **✅ Deployment**
- [ ] Namespace created
- [ ] Secrets created
- [ ] Redis deployed and healthy
- [ ] Rate limiter deployed and healthy
- [ ] Load balancer configured
- [ ] HPA configured

### **✅ Post-Deployment**
- [ ] Health checks passing
- [ ] Metrics collection working
- [ ] Alerting configured
- [ ] Performance baseline established
- [ ] Documentation updated
- [ ] Team trained on monitoring

---

## **📞 Support**

For deployment support:
- **Documentation**: Check this guide and README.md
- **Issues**: Create GitHub issues for bugs
- **Monitoring**: Use Grafana dashboards for insights
- **Logs**: Check Kubernetes logs for debugging

---

**🚀 Your production-ready rate limiter is now deployed and ready to handle enterprise workloads!**
