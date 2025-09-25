# Lua Script Demo: How Rate Limiting Works

## Scenario: API Request with Clock Skew

### Input:
- Client time: 1640995200123456 (microseconds)
- Redis time: 1640995200123456 (microseconds) 
- Skew detected: 25ms (client is 25ms ahead)
- Request: Allow 1 token for user "api:user123"

### Lua Script Execution:

```lua
-- 1. Get authoritative time from Redis
local t = redis.call('TIME')
local now_redis_micros = (tonumber(t[1]) * 1000000) + tonumber(t[2])
-- now_redis_micros = 1640995200123456

-- 2. Calculate skew
local detected_skew = now_micros - now_redis_micros
-- detected_skew = 25000 (25ms in microseconds)

-- 3. Get current bucket state
local data = redis.call('HMGET', key, 'tokens', 'last', 'client_skew')
-- tokens = 50, last = 1640995200000000, client_skew = 20000

-- 4. Calculate time elapsed and refill tokens
local delta = now_redis_micros - last
-- delta = 123456 microseconds
local refill = (delta / 1000000.0) * rate
-- refill = (0.123456 * 10.0) = 1.23456 tokens
tokens = math.min(burst, tokens + refill)
-- tokens = min(100, 50 + 1.23456) = 51.23456

-- 5. Check if skew is excessive and apply conservative mode
if math.abs(avg_skew) > 100000 then -- 100ms threshold
  rate = rate * 0.8  -- Reduce rate by 20%
end

-- 6. Check if request is allowed
if tokens >= n then  -- 51.23456 >= 1
  allowed = 1
  tokens = tokens - n  -- 51.23456 - 1 = 50.23456
else
  allowed = 0
  retry_after_ms = math.floor((need / rate) * 1000.0)
end

-- 7. Update bucket state atomically
redis.call('HMSET', key, 'tokens', 50.23456, 'last', 1640995200123456, 'client_skew', 22500)

-- 8. Set TTL for cleanup
redis.call('EXPIRE', key, 300)  -- 5 minutes

-- 9. Return decision
return {1, 50, 0, 5000}  -- [allowed=1, remaining=50, retry_after=0ms, reset_after=5000ms]
```

### Result:
```json
{
  "allowed": true,
  "remaining": 50,
  "retry_after": "0ms", 
  "reset_after": "5s",
  "limit": 100
}
```

## Key Benefits Demonstrated:

1. **Atomicity**: All operations happen in one Redis command
2. **Skew Awareness**: Detects and compensates for 25ms clock skew
3. **Conservative Mode**: Would reduce rate if skew > 100ms
4. **Performance**: Single network round trip
5. **Consistency**: No race conditions between multiple clients

## Without Lua Scripts (Race Condition Example):

```
Time 1: Client A reads tokens=50
Time 2: Client B reads tokens=50  
Time 3: Client A calculates new_tokens=49, writes tokens=49
Time 4: Client B calculates new_tokens=49, writes tokens=49
Result: Both clients allowed, but tokens should be 48!
```

## With Lua Scripts (Atomic):

```
Time 1: Client A executes script atomically → tokens=49
Time 2: Client B executes script atomically → tokens=48  
Result: Correct behavior, no race conditions!
```
