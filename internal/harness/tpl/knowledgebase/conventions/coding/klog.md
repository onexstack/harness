---
use: klog
title: KLog Conventions
short: 'Get klog logging conventions for Kubernetes-ecosystem components: klog.InfoS/ErrorS, log levels, structured KObj/KRef usage'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# klog Logging Convention (klog 日志打印规范)

In Kubernetes-style Go programming, use `k8s.io/klog/v2` for structured logging. This convention applies to Operators, Controllers, and Kube-APIServer-style components to maintain compatibility with the K8s ecosystem.

## Package Requirement (包要求)

- All Operators, Controllers, and Kube-APIServer-style components **must** use `k8s.io/klog/v2`.
- Always use structured logging methods: `klog.InfoS` and `klog.ErrorS`.

## Log Levels (日志级别)

| Level   | Method              |
|---------|---------------------|
| Error   | `klog.ErrorS`       |
| Warning | `klog.V(1).InfoS`   |
| Info    | `klog.V(2).InfoS`   |
| Debug   | `klog.V(4).InfoS`   |
| Trace   | `klog.V(5).InfoS`   |

## Log Message Format (日志消息格式)

Use flat key-value pairs with `klog.InfoS` / `klog.ErrorS`:

```go
klog.InfoS("received HTTP request", "method", "GET", "url", "/metrics", "latency", time.Second)
```

## Key-Value Pair Conventions (键值对规范)

0. **Key naming** — All keys MUST use `snake_case`, aligned with `harness convention slog` (e.g., `"url"` not `"URL"`).

1. **Kubernetes objects** — Prefer structured K8s object references:
   - `klog.KObj(obj)` — for a single Kubernetes resource object (e.g., `*v1.Pod`)
   - `klog.KObjSlice(objs)` — for a slice of Kubernetes resource objects (e.g., `[]*v1.Pod`)
   - `klog.KRef(namespace, name)` — for objects that are **not** standard Kubernetes resources

2. **Structured objects** — Pass structured objects directly rather than calling `.String()` on them.

3. **Byte slices** — When logging `[]byte` as a `string`, explicitly cast: `string(byteArray)`.

## Key Principle (核心原则)

Every log event is either an error or non-error. Therefore, only two methods are used:

- `klog.ErrorS` — for error events
- `klog.InfoS` — for all non-error events (Info, Warning, Debug, Trace controlled via `V(n)` level)
