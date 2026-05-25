# Circuit Breaker — Quickstart Guide

**Feature**: 026-circuit-breaker | **Date**: 2026-05-25

## Overview

The circuit breaker protects outbound HTTP calls (SendGrid, SES, S3, webhook) from cascading failures. When an external service fails repeatedly, the circuit opens and fast-fails subsequent requests. After a timeout, it half-opens to test recovery. On success, it closes again.

## Architecture

```
Service → CircuitBreakerHTTPClient.Do(req)
              ↓
         CircuitBreaker.Execute(name, fn)
              ↓
         ┌─── State Check ───┐
         │ CLOSED:  Execute fn │
         │ OPEN:    Return ErrCircuitOpen
         │ HALF:    Allow if < HalfOpenMax, else ErrCircuitOpen
         └───────────────────┘
              ↓ (on success/failure)
         Update Metrics + Persist to Redis (30s TTL)
              ↓ (on state change)
         EventBus.Publish("circuit_breaker.state_changed")
```

## Configuration

| Env Var | Default | Description |
|---------|---------|-------------|
| `CIRCUIT_BREAKER_MAX_FAILURES` | 5 | Consecutive failures before opening |
| `CIRCUIT_BREAKER_TIMEOUT` | 30s | Duration before Open→HalfOpen |
| `CIRCUIT_BREAKER_HALF_OPEN_MAX` | 3 | Max concurrent half-open test requests |
| `CIRCUIT_BREAKER_SUCCESS_THRESHOLD` | 3 | Successes needed to close from HalfOpen |
| `CIRCUIT_BREAKER_STATE_TTL_SEC` | 30 | Redis state key TTL (seconds) |
| `CIRCUIT_BREAKER_NAMES` | sendgrid,ses,s3,webhook | Comma-separated pre-registered breaker names |

## Quick Start

### 1. Run Migrations

No SQL migration needed — circuit breaker state is Redis-backed.

### 2. Sync Permissions

```bash
go run ./cmd/api permission:sync
```

This adds `circuit_breaker:view` and `circuit_breaker:manage` permissions.

### 3. Start the API

```bash
make serve
```

Circuit breakers initialize in Closed state. No manual setup required.

### 4. Check Circuit Status

```bash
# List all breakers
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/circuit-breakers

# Get specific breaker
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/circuit-breakers/sendgrid
```

### 5. Reset a Circuit

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/circuit-breakers/sendgrid/reset
```

## Integration Patterns

### HTTP-Based Providers (SendGrid, Webhooks)

```go
// cmd/api/main.go wiring
// NewHTTPClient creates an *http.Client wrapped with circuit breaker logic
cbHTTPClient := cbService.NewHTTPClient("sendgrid", ssrfCfg)
sendGridProvider.SetHTTPClient(cbHTTPClient)
```

The `CircuitBreakerHTTPClient` decorates the SSRF-safe `http.Client`. When the circuit is Open, `Do()` returns `CircuitOpenError` immediately — no outbound request.

### SDK-Based Providers (SES, S3)

```go
// cmd/api/main.go wiring — SES uses AWS SDK, not http.Client
// Wrap individual calls via Execute() with error-only function
result, err := cbService.Execute(ctx, "ses", func() error {
    return sesProvider.Send(ctx, email)
})
if errors.Is(err, errors.ErrCircuitOpen) {
    // Circuit is open — handle fast-fail
}
```

### Using Execute() Directly for S3

```go
// S3 storage driver has multiple methods — each call goes through the same breaker
// A Store() failure opens the breaker, which then rejects subsequent Get() calls too
// This is intentional: if S3 is down, all S3 operations should fast-fail
err := cbService.Execute(ctx, "s3", func() error {
    _, err := s3Client.PutObject(ctx, &s3.PutObjectInput{...})
    return err
})
```

## State Machine

```
         failures >= MaxFailures
CLOSED ──────────────────────────→ OPEN
  ↑                                  │
  │                                  │ timeout elapsed
  │ successes >= SuccessThreshold    ↓
  ↑                            HALF_OPEN
  │                                  │
  │                                  │ any failure
  └────────────────────────────── ← ─┘
```

## Error Handling

```go
// ErrCircuitOpen — circuit is open, request rejected
// errors.Is() works because CircuitOpenError wraps ErrCircuitOpen via Unwrap()
if errors.Is(err, errors.ErrCircuitOpen) {
    // Fast-fail without contacting external service
}

// errors.As() extracts BreakerName and State metadata
var cerr *errors.CircuitOpenError
if errors.As(err, &cerr) {
    log.Warn("circuit open", "breaker", cerr.BreakerName, "state", cerr.State)
}
```

## Redis Key Structure

- **Key**: `cb:{name}:state` (e.g., `cb:sendgrid:state`)
- **Counter Key**: `cb:{name}:half_open` (e.g., `cb:sendgrid:half_open`) — atomic counter for half-open request tracking via IncrBy/DecrBy
- **TTL**: 30 seconds, refreshed on every access
- **Value**: JSON with state + metrics (state key), integer counter (half_open key)
- **Fail-open**: If Redis is unavailable, circuit breakers allow traffic through (log warning)

## Observability

- **API**: GET endpoints show state, metrics, timestamps
- **Audit Log**: Manual resets logged with actor, breaker name, previous state
- **EventBus**: `circuit_breaker.state_changed` event on transitions
- **Structured Logging**: State transitions logged via `internal/logger`