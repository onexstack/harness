---
use: observability
title: 'Observability: Metrics & Tracing'
short: 'Get observability conventions: metrics, distributed tracing, and the three-pillar model'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Observability: Metrics & Tracing Conventions (可观测性规范)

Observability goes beyond logging. It requires three pillars — structured logging, distributed tracing, and metrics — working together to provide a complete picture of system behavior in production. Logs tell you what happened; traces show you the path; metrics quantify the impact.

> **Note:** Logging conventions are covered separately in `logging.md`, `slog.md`, and `klog.md`. This document focuses on metrics and tracing.

## Why Metrics & Tracing Conventions Matter

| Problem | Description |
|---|---|
| No request visibility | Without traces, debugging distributed call chains requires guesswork |
| Unknown system health | Without metrics, you don't know about degradation until users report it |
| Missing alert signals | Uninstrumented services are invisible to monitoring systems |
| Inconsistent metric names | Ad-hoc naming makes dashboards and alerting rules fragile |
| High cardinality metrics | Unbounded label values cause memory explosion in metrics systems |

---

## Core Principles (强制)

| # | Rule | Details |
|---|---|---|
| 1 | Every service MUST have health check endpoints | `/healthz` for liveness, `/readyz` for readiness |
| 2 | Every HTTP/gRPC handler MUST propagate trace context | Use OpenTelemetry for distributed tracing |
| 3 | Key business operations MUST emit Prometheus metrics | Error rates, latency, throughput at minimum |
| 4 | Metrics and traces MUST be correlated | Inject `trace_id` into log entries via `otelslog` bridge |
| 5 | Use existing onexstack observability packages | `pkg/otel`, `pkg/otelslog` — do not re-implement |
| 6 | Avoid high-cardinality label values | User IDs, request IDs, email addresses belong in traces/logs, not metric labels |
| 7 | Default dashboards and alerts are required | New services must include baseline monitoring |

---

## Distributed Tracing with OpenTelemetry

```go
// ✓ Good — trace context propagation in HTTP handler
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
    ctx := r.Context() // carries trace context from incoming request

    // Span for this operation
    ctx, span := otel.Tracer("orders").Start(ctx, "GetOrder")
    defer span.End()

    // Trace context propagates to downstream calls automatically
    order, err := h.service.GetOrder(ctx, orderID)
    if err != nil {
        span.RecordError(err)
        span.SetStatus(codes.Error, err.Error())
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    json.NewEncoder(w).Encode(order)
}
```

---

## Prometheus Metrics

### Metric Types

| Type | Use for | Example |
|---|---|---|
| Counter | Monotonically increasing counts | Total requests, total errors, bytes processed |
| Gauge | Values that go up and down | Active connections, queue depth, memory usage |
| Histogram | Distribution of values across buckets | Request latency, response size, processing time |
| Summary | Client-side percentiles (rarely used) | Prefer Histograms in most cases |

### Naming Convention

```
<namespace>_<subsystem>_<name>_<unit>

Example: harness_api_requests_total
         harness_order_processing_duration_seconds
         harness_cache_hit_ratio
```

### Implementation Pattern

```go
// ✓ Good — structured metric registration
var (
    requestsTotal = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "harness_api_requests_total",
            Help: "Total number of API requests processed.",
        },
        []string{"method", "path", "status"},
    )

    requestDuration = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "harness_api_request_duration_seconds",
            Help:    "Request duration in seconds.",
            Buckets: prometheus.DefBuckets,
        },
        []string{"method", "path"},
    )
)

func metricsMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        recorder := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}
        next.ServeHTTP(recorder, r)

        duration := time.Since(start).Seconds()
        status := strconv.Itoa(recorder.statusCode)

        requestsTotal.WithLabelValues(r.Method, r.URL.Path, status).Inc()
        requestDuration.WithLabelValues(r.Method, r.URL.Path).Observe(duration)
    })
}
```

---

## Signal Correlation

The three signals (logs, traces, metrics) should be correlated for maximum debugging power:

```go
// ✓ Good — inject trace context into structured logs
import "github.com/onexstack/onexstack/pkg/otelslog"

func (s *Service) ProcessOrder(ctx context.Context, orderID string) error {
    // otelslog bridge automatically injects trace_id and span_id
    slog.InfoContext(ctx, "processing order started", "order_id", orderID)
    // ...
}
```

---

## The Four Golden Signals

Monitor these for every service:

| Signal | Metric | Alert Threshold |
|---|---|---|
| **Latency** | Request duration (p50, p95, p99) | p99 > 2× baseline |
| **Traffic** | Request rate (requests/sec) | Sudden drop or spike |
| **Errors** | Error rate (% of requests) | > 1% error rate |
| **Saturation** | Resource utilization | CPU > 80%, memory > 85% |

---

## Health Check Endpoints

```go
// ✓ Good — standard health check endpoints
// GET /healthz — liveness: is the process alive?
// GET /readyz  — readiness: can the process serve requests?
```

---

## Continuous Profiling

```go
// ✓ Good — expose pprof endpoint for profiling (internal/restricted only)
import _ "net/http/pprof"

// In production, use Pyroscope or similar for continuous profiling
```

---

## Definition of Done

Before deploying a service, verify:
- [ ] `/healthz` and `/readyz` endpoints return correct status
- [ ] OpenTelemetry spans propagate through all service boundaries
- [ ] Prometheus metrics emit for request rate, latency, and error rate
- [ ] `trace_id` appears in all structured log entries
- [ ] Grafana dashboard exists with the four golden signals
- [ ] Alerting rule exists for error rate > threshold
- [ ] Pprof endpoint is available (internal network only)
- [ ] Metric label cardinality is bounded and reviewed

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| User ID as metric label | Put in trace/log context; labels must be low-cardinality |
| No trace context propagation | Always pass `ctx` to downstream calls |
| Custom business metric naming | Follow `<namespace>_<subsystem>_<name>_<unit>` convention |
| Tracing in production without sampling | Configure sampling rate to control overhead |
| No health check endpoints | Every service needs `/healthz` and `/readyz` |

> **Level:** 建议 (Recommended). Observability is essential for production services. New projects should adopt these patterns from the start. Existing projects should add instrumentation incrementally.
