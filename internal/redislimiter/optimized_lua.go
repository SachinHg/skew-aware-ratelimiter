package redislimiter

import (
	"github.com/redis/go-redis/v9"
)

// optimizedTokenBucketLua implements an optimized token bucket with reduced Redis operations.
// KEYS[1] -> token key
// ARGV: limit, burst, refill_rate_per_sec (float), now_micros, n (tokens to consume)
// Returns: allowed (1/0), remaining, retry_after_millis, reset_after_millis
const optimizedTokenBucketLua = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local rate = tonumber(ARGV[3]) -- tokens per second
local now_micros = tonumber(ARGV[4])
local n = tonumber(ARGV[5]) or 1

-- Always use Redis TIME for authoritative time
local t = redis.call('TIME')
local now_redis_micros = (tonumber(t[1]) * 1000000) + tonumber(t[2])

-- Get current bucket state in a single operation
local data = redis.call('HMGET', key, 'tokens', 'last', 'client_skew')
local tokens = tonumber(data[1])
local last = tonumber(data[2])
local client_skew = tonumber(data[3]) or 0

-- Initialize bucket if needed
if tokens == nil then
  tokens = limit
  last = now_redis_micros
  client_skew = 0
end

-- Calculate skew between client and Redis time
local detected_skew = now_micros - now_redis_micros
local avg_skew = (client_skew + detected_skew) / 2

-- Use Redis time for refill calculation
local delta = now_redis_micros - last
if delta < 0 then
  delta = 0
end

-- Refill tokens based on elapsed time
local refill = (delta / 1000000.0) * rate
tokens = math.min(burst, tokens + refill)

-- Apply conservative adjustments if significant skew detected
local skew_threshold = 100000 -- 100ms in microseconds
if math.abs(avg_skew) > skew_threshold then
  -- Reduce effective rate by 20% when skew is detected
  rate = rate * 0.8
  -- Recalculate refill with adjusted rate
  refill = (delta / 1000000.0) * rate
  tokens = math.min(burst, tokens + refill)
end

local allowed = 0
local retry_after_ms = 0
local reset_after_ms = 0

-- Check if we have enough tokens
if tokens >= n then
  allowed = 1
  tokens = tokens - n
else
  allowed = 0
  local need = n - tokens
  retry_after_ms = math.floor((need / rate) * 1000.0)
end

-- Compute time to full reset (to reach limit)
reset_after_ms = math.floor(((limit - tokens) / rate) * 1000.0)

-- Update bucket state in a single operation
redis.call('HMSET', key, 'tokens', tokens, 'last', now_redis_micros, 'client_skew', avg_skew)

-- Set TTL to allow idle keys to expire (only if not already set)
if redis.call('TTL', key) == -1 then
  local ttl_sec = math.max(1, math.ceil((burst / rate) * 3))
  redis.call('EXPIRE', key, ttl_sec)
end

return { allowed, math.floor(tokens + 0.5), retry_after_ms, reset_after_ms }
`

// optimizedSlidingWindowLua implements an optimized sliding window rate limiter.
// KEYS[1] -> window key
// ARGV: limit, window_size_millis, now_millis, n (requests to consume)
// Returns: allowed (1/0), remaining, retry_after_millis, reset_after_millis
const optimizedSlidingWindowLua = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window_size = tonumber(ARGV[2])
local now_millis = tonumber(ARGV[3])
local n = tonumber(ARGV[4]) or 1

-- Always use Redis TIME for authoritative time
local t = redis.call('TIME')
local now_redis_millis = (tonumber(t[1]) * 1000) + math.floor(tonumber(t[2]) / 1000)

-- Use Redis time for calculations
local window_start = now_redis_millis - window_size

-- Remove expired entries and count current requests in a single operation
local expired_count = redis.call('ZREMRANGEBYSCORE', key, 0, window_start)
local current_count = redis.call('ZCARD', key)

local allowed = 0
local remaining = 0
local retry_after_ms = 0
local reset_after_ms = 0

-- Check if we can allow the request
if current_count + n <= limit then
  allowed = 1
  remaining = limit - current_count - n
  
  -- Add new requests to the sorted set
  for i = 1, n do
    redis.call('ZADD', key, now_redis_millis, now_redis_millis .. ':' .. i)
  end
else
  allowed = 0
  remaining = math.max(0, limit - current_count)
  
  -- Calculate retry after time based on oldest entry
  if current_count > 0 then
    local oldest_entry = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
    if #oldest_entry >= 2 then
      local oldest_time = tonumber(oldest_entry[2])
      retry_after_ms = math.max(0, window_start + window_size - now_redis_millis)
    end
  end
end

-- Calculate reset after time
reset_after_ms = window_size

-- Set TTL to allow idle keys to expire (only if not already set)
if redis.call('TTL', key) == -1 then
  local ttl_sec = math.max(1, math.ceil(window_size / 1000) + 1)
  redis.call('EXPIRE', key, ttl_sec)
end

return { allowed, remaining, retry_after_ms, reset_after_ms }
`

// batchOperationsLua implements batch operations for multiple keys.
// KEYS: list of keys to process
// ARGV: limit, burst, refill_rate_per_sec, now_micros, n (for each key)
// Returns: array of results for each key
const batchOperationsLua = `
local results = {}
local limit = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local rate = tonumber(ARGV[3])
local now_micros = tonumber(ARGV[4])
local n = tonumber(ARGV[5]) or 1

-- Get Redis time once for all operations
local t = redis.call('TIME')
local now_redis_micros = (tonumber(t[1]) * 1000000) + tonumber(t[2])

-- Process each key
for i = 1, #KEYS do
  local key = KEYS[i]
  
  -- Get current bucket state
  local data = redis.call('HMGET', key, 'tokens', 'last')
  local tokens = tonumber(data[1])
  local last = tonumber(data[2])
  
  -- Initialize bucket if needed
  if tokens == nil then
    tokens = limit
    last = now_redis_micros
  end
  
  -- Calculate refill
  local delta = now_redis_micros - last
  if delta < 0 then
    delta = 0
  end
  
  local refill = (delta / 1000000.0) * rate
  tokens = math.min(burst, tokens + refill)
  
  -- Check if we have enough tokens
  local allowed = 0
  local retry_after_ms = 0
  
  if tokens >= n then
    allowed = 1
    tokens = tokens - n
  else
    allowed = 0
    local need = n - tokens
    retry_after_ms = math.floor((need / rate) * 1000.0)
  end
  
  -- Update bucket state
  redis.call('HMSET', key, 'tokens', tokens, 'last', now_redis_micros)
  
  -- Set TTL if needed
  if redis.call('TTL', key) == -1 then
    local ttl_sec = math.max(1, math.ceil((burst / rate) * 3))
    redis.call('EXPIRE', key, ttl_sec)
  end
  
  table.insert(results, {allowed, math.floor(tokens + 0.5), retry_after_ms})
end

return results
`

// scriptCache holds compiled Lua scripts for performance.
var scriptCache = struct {
	tokenBucket     *redis.Script
	slidingWindow   *redis.Script
	batchOperations *redis.Script
}{
	tokenBucket:     redis.NewScript(optimizedTokenBucketLua),
	slidingWindow:   redis.NewScript(optimizedSlidingWindowLua),
	batchOperations: redis.NewScript(batchOperationsLua),
}

// getTokenBucketScript returns the compiled token bucket script.
func getTokenBucketScript() *redis.Script {
	return scriptCache.tokenBucket
}

// getSlidingWindowScript returns the compiled sliding window script.
func getSlidingWindowScript() *redis.Script {
	return scriptCache.slidingWindow
}

// getBatchOperationsScript returns the compiled batch operations script.
func getBatchOperationsScript() *redis.Script {
	return scriptCache.batchOperations
}
