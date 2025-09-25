# 🏗️ **System Architecture Documentation**

This document provides a comprehensive overview of the Skew-Aware Rate Limiter architecture, including system diagrams, component interactions, and data flow.

## **📋 Table of Contents**

- [**System Overview**](#system-overview)
- [**Component Architecture**](#component-architecture)
- [**Data Flow Diagrams**](#data-flow-diagrams)
- [**Deployment Architecture**](#deployment-architecture)
- [**Security Architecture**](#security-architecture)
- [**Monitoring Architecture**](#monitoring-architecture)

---

## **🎯 System Overview**

### **High-Level Architecture**

```mermaid
graph TB
    subgraph "Client Applications"
        C1[Web App]
        C2[Mobile App]
        C3[API Client]
        C4[Microservice]
    end
    
    subgraph "Rate Limiter Service"
        RL[Rate Limiter API]
        MW[HTTP Middleware]
        CB[Circuit Breaker]
        SK[Skew Detector]
        CA[Intelligent Cache]
    end
    
    subgraph "Storage Layer"
        RD[(Redis Cluster)]
        RD1[(Redis Master)]
        RD2[(Redis Replica)]
    end
    
    subgraph "Monitoring"
        MT[Metrics Collector]
        HL[Health Monitor]
        PR[Performance Monitor]
    end
    
    C1 --> MW
    C2 --> MW
    C3 --> MW
    C4 --> MW
    
    MW --> RL
    RL --> CB
    RL --> SK
    RL --> CA
    RL --> RD
    
    RD1 --> RD2
    RL --> MT
    RL --> HL
    RL --> PR
```

### **Key Characteristics**

- **Skew-Aware**: Automatically detects and compensates for clock differences
- **High Performance**: 6,000+ RPS with sub-5ms latency
- **Fault Tolerant**: Circuit breaker patterns and graceful degradation
- **Scalable**: Horizontal scaling with Redis cluster support
- **Secure**: Authentication, input validation, and TLS encryption
- **Observable**: Comprehensive metrics and health monitoring

---

## **🧩 Component Architecture**

### **Core Components**

```mermaid
graph LR
    subgraph "HTTP Layer"
        HTTP[HTTP Server]
        MW[Middleware]
        VAL[Input Validator]
    end
    
    subgraph "Rate Limiting Engine"
        RL[Rate Limiter]
        TB[Token Bucket]
        SW[Sliding Window]
        SK[Skew Detector]
    end
    
    subgraph "Storage & Caching"
        CA[Intelligent Cache]
        RD[Redis Client]
        LUA[Lua Scripts]
    end
    
    subgraph "Fault Tolerance"
        CB[Circuit Breaker]
        RET[Retry Logic]
        FALL[Fallback Handler]
    end
    
    subgraph "Monitoring"
        MT[Metrics Collector]
        HL[Health Checker]
        PERF[Performance Monitor]
    end
    
    HTTP --> MW
    MW --> VAL
    MW --> RL
    
    RL --> TB
    RL --> SW
    RL --> SK
    
    RL --> CA
    RL --> RD
    RD --> LUA
    
    RL --> CB
    CB --> RET
    CB --> FALL
    
    RL --> MT
    RL --> HL
    RL --> PERF
```

### **Component Details**

#### **1. HTTP Layer**
- **HTTP Server**: Go net/http server with graceful shutdown
- **Middleware**: Request/response processing and rate limiting
- **Input Validator**: Request validation and sanitization

#### **2. Rate Limiting Engine**
- **Rate Limiter**: Main orchestrator for rate limiting decisions
- **Token Bucket**: Smooth rate limiting with burst capacity
- **Sliding Window**: Strict window-based rate limiting
- **Skew Detector**: Clock synchronization and skew compensation

#### **3. Storage & Caching**
- **Intelligent Cache**: LRU/LFU cache with dynamic TTL
- **Redis Client**: Connection pooling and failover
- **Lua Scripts**: Atomic rate limiting operations

#### **4. Fault Tolerance**
- **Circuit Breaker**: Three-state fault tolerance
- **Retry Logic**: Exponential backoff and jitter
- **Fallback Handler**: Graceful degradation

#### **5. Monitoring**
- **Metrics Collector**: Lock-free metrics collection
- **Health Checker**: System health monitoring
- **Performance Monitor**: Real-time performance tracking

---

## **🔄 Data Flow Diagrams**

### **Request Processing Flow**

```mermaid
sequenceDiagram
    participant C as Client
    participant MW as Middleware
    participant VAL as Validator
    participant RL as Rate Limiter
    participant CA as Cache
    participant CB as Circuit Breaker
    participant RD as Redis
    participant LUA as Lua Script
    
    C->>MW: HTTP Request
    MW->>VAL: Validate Request
    VAL-->>MW: Validation Result
    
    alt Validation Failed
        MW-->>C: 400 Bad Request
    else Validation Passed
        MW->>RL: Check Rate Limit
        
        RL->>CA: Check Cache
        alt Cache Hit
            CA-->>RL: Cached Decision
        else Cache Miss
            RL->>CB: Execute with Circuit Breaker
            
            alt Circuit Open
                CB-->>RL: Fail Fast
                RL-->>MW: Conservative Decision
            else Circuit Closed/Half-Open
                CB->>RD: Execute Lua Script
                RD->>LUA: Rate Limit Logic
                LUA-->>RD: Decision + Metadata
                RD-->>CB: Result
                CB-->>RL: Success
                
                RL->>CA: Cache Decision
                CA-->>RL: Cache Updated
            end
        end
        
        RL-->>MW: Rate Limit Decision
        MW-->>C: HTTP Response + Headers
    end
```

### **Skew Detection Flow**

```mermaid
sequenceDiagram
    participant RL as Rate Limiter
    participant SK as Skew Detector
    participant RD as Redis
    participant LUA as Lua Script
    
    RL->>SK: Should Check Skew?
    
    alt Skew Check Needed
        SK->>RD: Get Redis Time
        RD->>LUA: TIME Command
        LUA-->>RD: Current Time
        RD-->>SK: Redis Timestamp
        
        SK->>SK: Calculate Skew
        SK->>SK: Update Skew History
        
        alt Excessive Skew Detected
            SK-->>RL: Enable Conservative Mode
        else Normal Skew
            SK-->>RL: Standard Mode
        end
    else Skip Check
        SK-->>RL: Use Cached Skew
    end
    
    RL->>RD: Rate Limit with Skew Compensation
    RD->>LUA: Execute with Skew Adjustment
    LUA-->>RD: Adjusted Decision
    RD-->>RL: Final Decision
```

### **Cache Management Flow**

```mermaid
sequenceDiagram
    participant RL as Rate Limiter
    participant CA as Cache
    participant BG as Background Process
    
    RL->>CA: Get Decision
    CA->>CA: Check Expiration
    
    alt Entry Expired
        CA-->>RL: Cache Miss
        RL->>RL: Process Request
        RL->>CA: Set New Entry
    else Entry Valid
        CA->>CA: Update Access Time
        CA-->>RL: Cached Decision
    end
    
    loop Background Cleanup
        BG->>CA: Cleanup Expired
        CA->>CA: Remove Expired Entries
    end
    
    loop Background Refresh
        BG->>CA: Find Stale Entries
        CA->>CA: Mark for Refresh
        BG->>RL: Refresh Stale Entries
    end
```

---

## **🚀 Deployment Architecture**

### **Docker Compose Setup**

```mermaid
graph TB
    subgraph "Docker Network"
        subgraph "Rate Limiter Service"
            RL[Rate Limiter Container]
            RL_PORT[Port 8080]
        end
        
        subgraph "Redis Cluster"
            RD1[Redis Master]
            RD1_PORT[Port 6379]
            RD2[Redis Replica]
            RD2_PORT[Port 6380]
        end
        
        subgraph "Monitoring Stack"
            PROM[Prometheus]
            PROM_PORT[Port 9090]
            GRAF[Grafana]
            GRAF_PORT[Port 3000]
            CAD[cAdvisor]
            CAD_PORT[Port 8080]
        end
        
        subgraph "Load Testing"
            K6[k6 Load Tester]
            AB[Apache Bench]
        end
    end
    
    RL --> RD1
    RD1 --> RD2
    
    RL --> PROM
    RL --> CAD
    PROM --> GRAF
    
    K6 --> RL
    AB --> RL
```

### **Kubernetes Deployment**

```mermaid
graph TB
    subgraph "Kubernetes Cluster"
        subgraph "Rate Limiter Namespace"
            subgraph "Rate Limiter Deployment"
                RL1[Rate Limiter Pod 1]
                RL2[Rate Limiter Pod 2]
                RL3[Rate Limiter Pod 3]
            end
            
            subgraph "Redis StatefulSet"
                RD1[Redis Master Pod]
                RD2[Redis Replica Pod 1]
                RD3[Redis Replica Pod 2]
            end
            
            subgraph "Services"
                RL_SVC[Rate Limiter Service]
                RD_SVC[Redis Service]
            end
            
            subgraph "ConfigMaps"
                CONFIG[Configuration]
                SCRIPTS[Lua Scripts]
            end
            
            subgraph "Secrets"
                SECRETS[Redis Password]
                TOKENS[Auth Tokens]
            end
        end
        
        subgraph "Monitoring Namespace"
            PROM[Prometheus]
            GRAF[Grafana]
            ALERT[AlertManager]
        end
        
        subgraph "Ingress"
            ING[Ingress Controller]
            LB[Load Balancer]
        end
    end
    
    LB --> ING
    ING --> RL_SVC
    RL_SVC --> RL1
    RL_SVC --> RL2
    RL_SVC --> RL3
    
    RL1 --> RD_SVC
    RL2 --> RD_SVC
    RL3 --> RD_SVC
    RD_SVC --> RD1
    RD_SVC --> RD2
    RD_SVC --> RD3
    
    RL1 --> CONFIG
    RL2 --> CONFIG
    RL3 --> CONFIG
    
    RL1 --> SECRETS
    RL2 --> SECRETS
    RL3 --> SECRETS
    
    RL1 --> PROM
    RL2 --> PROM
    RL3 --> PROM
    PROM --> GRAF
    PROM --> ALERT
```

---

## **🔒 Security Architecture**

### **Security Layers**

```mermaid
graph TB
    subgraph "External Security"
        TLS[TLS Encryption]
        AUTH[Authentication]
        RBAC[Role-Based Access]
    end
    
    subgraph "Application Security"
        VAL[Input Validation]
        SAN[Input Sanitization]
        RATE[Rate Limiting]
    end
    
    subgraph "Infrastructure Security"
        NET[Network Security]
        SEC[Secrets Management]
        AUDIT[Audit Logging]
    end
    
    subgraph "Data Security"
        ENC[Data Encryption]
        BACKUP[Backup Security]
        ACCESS[Access Control]
    end
    
    TLS --> VAL
    AUTH --> SAN
    RBAC --> RATE
    
    VAL --> NET
    SAN --> SEC
    RATE --> AUDIT
    
    NET --> ENC
    SEC --> BACKUP
    AUDIT --> ACCESS
```

### **Security Components**

#### **1. External Security**
- **TLS Encryption**: End-to-end encryption for all communications
- **Authentication**: Bearer token authentication for monitoring endpoints
- **RBAC**: Role-based access control for different user types

#### **2. Application Security**
- **Input Validation**: Comprehensive validation of all inputs
- **Input Sanitization**: Cleaning and filtering of user data
- **Rate Limiting**: Protection against abuse and DoS attacks

#### **3. Infrastructure Security**
- **Network Security**: Firewall rules and network segmentation
- **Secrets Management**: Secure storage of passwords and tokens
- **Audit Logging**: Comprehensive logging of all security events

#### **4. Data Security**
- **Data Encryption**: Encryption at rest and in transit
- **Backup Security**: Secure backup and recovery procedures
- **Access Control**: Fine-grained access control mechanisms

---

## **📊 Monitoring Architecture**

### **Monitoring Stack**

```mermaid
graph TB
    subgraph "Application Metrics"
        APP[Rate Limiter App]
        METRICS[Custom Metrics]
        HEALTH[Health Checks]
    end
    
    subgraph "Infrastructure Metrics"
        CONTAINER[Container Metrics]
        SYSTEM[System Metrics]
        NETWORK[Network Metrics]
    end
    
    subgraph "Storage Metrics"
        REDIS[Redis Metrics]
        CACHE[Cache Metrics]
        DISK[Disk Metrics]
    end
    
    subgraph "Collection Layer"
        PROM[Prometheus]
        EXPORT[Exporters]
        AGENT[Monitoring Agent]
    end
    
    subgraph "Storage Layer"
        TSDB[Time Series DB]
        RETENTION[Retention Policy]
        COMPRESSION[Data Compression]
    end
    
    subgraph "Visualization Layer"
        GRAF[Grafana]
        DASH[Dashboards]
        ALERT[Alerting]
    end
    
    APP --> METRICS
    APP --> HEALTH
    
    CONTAINER --> EXPORT
    SYSTEM --> EXPORT
    NETWORK --> EXPORT
    
    REDIS --> EXPORT
    CACHE --> EXPORT
    DISK --> EXPORT
    
    METRICS --> PROM
    HEALTH --> PROM
    EXPORT --> PROM
    AGENT --> PROM
    
    PROM --> TSDB
    TSDB --> RETENTION
    TSDB --> COMPRESSION
    
    TSDB --> GRAF
    GRAF --> DASH
    GRAF --> ALERT
```

### **Key Metrics Categories**

#### **1. Application Metrics**
- **Request Rate**: Requests per second
- **Response Time**: Latency percentiles (P50, P95, P99)
- **Error Rate**: Percentage of failed requests
- **Rate Limit Effectiveness**: Allow/deny ratios

#### **2. Infrastructure Metrics**
- **CPU Usage**: CPU utilization per container
- **Memory Usage**: Memory consumption and garbage collection
- **Network I/O**: Network throughput and latency
- **Disk I/O**: Disk usage and I/O operations

#### **3. Storage Metrics**
- **Redis Performance**: Operations per second, latency
- **Cache Hit Rate**: Cache efficiency metrics
- **Storage Usage**: Disk space and memory usage
- **Connection Pool**: Active and idle connections

#### **4. Business Metrics**
- **User Activity**: Active users and session duration
- **API Usage**: Endpoint popularity and usage patterns
- **Geographic Distribution**: Request origins and patterns
- **Peak Hours**: Traffic patterns and peak usage times

---

## **🔄 Scalability Architecture**

### **Horizontal Scaling**

```mermaid
graph TB
    subgraph "Load Balancer"
        LB[Load Balancer]
        LB1[LB Instance 1]
        LB2[LB Instance 2]
    end
    
    subgraph "Rate Limiter Instances"
        RL1[Rate Limiter 1]
        RL2[Rate Limiter 2]
        RL3[Rate Limiter 3]
        RL4[Rate Limiter 4]
    end
    
    subgraph "Redis Cluster"
        RD1[Redis Master]
        RD2[Redis Replica 1]
        RD3[Redis Replica 2]
        RD4[Redis Replica 3]
    end
    
    subgraph "Monitoring Cluster"
        MON1[Monitoring 1]
        MON2[Monitoring 2]
        MON3[Monitoring 3]
    end
    
    LB1 --> RL1
    LB1 --> RL2
    LB2 --> RL3
    LB2 --> RL4
    
    RL1 --> RD1
    RL2 --> RD1
    RL3 --> RD1
    RL4 --> RD1
    
    RD1 --> RD2
    RD1 --> RD3
    RD1 --> RD4
    
    RL1 --> MON1
    RL2 --> MON2
    RL3 --> MON3
    RL4 --> MON1
```

### **Scaling Strategies**

#### **1. Application Scaling**
- **Horizontal Scaling**: Multiple rate limiter instances
- **Load Balancing**: Distribute requests across instances
- **Session Affinity**: Optional sticky sessions for consistency

#### **2. Storage Scaling**
- **Redis Cluster**: Horizontal scaling of Redis instances
- **Read Replicas**: Distribute read operations
- **Sharding**: Partition data across multiple Redis instances

#### **3. Monitoring Scaling**
- **Federated Monitoring**: Multiple monitoring instances
- **Data Partitioning**: Distribute metrics collection
- **Aggregation**: Centralized metrics aggregation

---

## **📚 Additional Resources**

- [**API Documentation**](../api/openapi.yaml)
- [**Configuration Guide**](../configuration/)
- [**Deployment Guide**](../deployment/)
- [**Performance Tuning**](../performance/)
- [**Security Guide**](../security/)
- [**Troubleshooting Guide**](../troubleshooting/)

---

## **🤝 Contributing**

Want to improve this architecture documentation? Please submit a pull request with your suggestions!
