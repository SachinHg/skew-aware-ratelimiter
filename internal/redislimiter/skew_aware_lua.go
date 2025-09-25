package redislimiter

// skewAwareTokenBucketLua implements a skew-aware token bucket using Redis.
// It includes enhanced skew detection and conservative mode handling.
// KEYS[1] -> token key
// ARGV: limit, burst, refill_rate_per_sec (float), now_micros, n (tokens to consume)
// Returns: allowed (1/0), remaining, retry_after_millis, reset_after_millis
const skewAwareTokenBucketLua = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local rate = tonumber(ARGV[3]) -- tokens per second
local now_micros = tonumber(ARGV[4])
local n = tonumber(ARGV[5]) or 1

-- Always use Redis TIME for authoritative time
local t = redis.call('TIME')
local now_redis_micros = (tonumber(t[1]) * 1000000) + tonumber(t[2])

-- Store both client and Redis times for skew analysis
local client_time_key = key .. ':client_time'
local redis_time_key = key .. ':redis_time'

-- Get current bucket state
local data = redis.call('HMGET', key, 'tokens', 'last', 'client_skew')
local tokens = tonumber(data[1])
local last = tonumber(data[2])
local client_skew = tonumber(data[3]) or 0

-- Initialize bucket if needed
if tokens == nil then
  tokens = limit
  last = now_redis_micros
  redis.call('HSET', key, 'tokens', tokens, 'last', last, 'client_skew', 0)
end

-- Calculate skew between client and Redis time
local detected_skew = now_micros - now_redis_micros
local avg_skew = (client_skew + detected_skew) / 2

-- Store skew information for monitoring
redis.call('HSET', key, 'client_skew', avg_skew)
redis.call('HSET', client_time_key, 'last', now_micros)
redis.call('HSET', redis_time_key, 'last', now_redis_micros)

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

-- Update bucket state
redis.call('HMSET', key, 'tokens', tokens, 'last', now_redis_micros, 'client_skew', avg_skew)

-- Set TTL to allow idle keys to expire
local ttl_sec = math.max(1, math.ceil((burst / rate) * 3))
redis.call('EXPIRE', key, ttl_sec)
redis.call('EXPIRE', client_time_key, ttl_sec)
redis.call('EXPIRE', redis_time_key, ttl_sec)

return { allowed, math.floor(tokens + 0.5), retry_after_ms, reset_after_ms }
`

// slidingWindowLua implements a sliding window rate limiter.
// KEYS[1] -> window key
// ARGV: limit, window_size_ms, now_micros, n (requests)
// Returns: allowed (1/0), remaining, retry_after_millis, reset_after_millis
const slidingWindowLua = `
local key = KEYS[1]
local limit = tonumber(ARGV[1])
local window_size_ms = tonumber(ARGV[2])
local now_micros = tonumber(ARGV[3])
local n = tonumber(ARGV[4]) or 1

-- Always use Redis TIME for authoritative time
local t = redis.call('TIME')
local now_redis_micros = (tonumber(t[1]) * 1000000) + tonumber(t[2])
local now_ms = math.floor(now_redis_micros / 1000)

-- Calculate window boundaries
local window_start = now_ms - window_size_ms

-- Remove expired entries
redis.call('ZREMRANGEBYSCORE', key, '-inf', window_start)

-- Count current requests in window
local current_count = redis.call('ZCARD', key)

-- Check if we can add more requests
local allowed = 0
local remaining = limit - current_count
local retry_after_ms = 0
local reset_after_ms = window_size_ms

if remaining >= n then
  allowed = 1
  -- Add new requests to the window
  for i = 1, n do
    redis.call('ZADD', key, now_ms, now_micros .. ':' .. i)
  end
  remaining = remaining - n
else
  allowed = 0
  -- Calculate when the oldest request will expire
  local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
  if #oldest >= 2 then
    local oldest_time = tonumber(oldest[2])
    retry_after_ms = oldest_time + window_size_ms - now_ms
  else
    retry_after_ms = window_size_ms
  end
end

-- Set TTL to clean up the key when it becomes idle
redis.call('EXPIRE', key, math.ceil(window_size_ms / 1000) + 10)

return { allowed, math.max(0, remaining), retry_after_ms, reset_after_ms }
`
