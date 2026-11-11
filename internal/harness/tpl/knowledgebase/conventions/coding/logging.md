---
use: logging
title: Logging Conventions
short: 'Get mandatory logging rules: English-only, structured KV format, log levels, past tense, no sensitive data'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Logging Conventions (日志规范)

In project development, logging is a high-frequency operation. Log packages provide various interfaces for recording logs, but logging must follow certain conventions.

## Why Logging Conventions Matter

If you encounter any of the following when reading logs, your logging needs standardization:

| Problem | Description |
|---|---|
| Excessive/Redundant Logs | Too many irrelevant or redundant log entries make log files bloated and hard to search |
| Lack of Consistency | Inconsistent log formats across modules make parsing and analysis difficult |
| Missing Context | Only raw errors logged without request params, key variable values, etc. -- forces reproduction to troubleshoot |
| Duplicate Error Logging | Same error logged at multiple layers (e.g., Biz + Store layers) causing noise, performance degradation, and storage waste |
| Lost Root Cause | Original error lost when errors are wrapped and propagated upward |

Following logging conventions provides these benefits:

| Benefit | Description |
|---|---|
| Readability | Uniform format, structure, and semantics make logs easier to understand |
| Maintainability | Standardized levels, categories, and naming make logs easier to manage and filter |
| Searchability | Consistent keywords, tags, and structure enable fast searching with log analysis tools |
| Troubleshooting | Rich context (timestamps, request params, stack traces) speeds up fault localization |
| Performance Optimization | Standardized metrics enable better monitoring and identification of performance bottlenecks |

The OneX project's logging conventions fall into two categories:

- **Mandatory (强制)**: Rules that ALL components must follow
- **Recommended (建议)**: Rules to follow selectively as needed

---

## Mandatory Rules (强制规范)

| # | Rule | Details |
|---|---|---|
| 1 | Use English for all logs | No Chinese or other non-ASCII in log messages |
| 2 | Choose correct log level | Explicitly select Debug/Info/Warn/Error/Panic/Fatal |
| 3 | Structured logging with KV pattern | Never concatenate strings; use key-value pairs |
| 4 | Start with lowercase, no trailing period (?, ! acceptable but not recommended) | e.g., `slog.ErrorContext(ctx, "failed to create lru cache", "error", "LRU too large")` |
| 5 | Use past tense for error/failure logs | `could not delete B` NOT `cannot delete B`. Success/status logs may use present tense (e.g., `initializing idempotent cache`) |
| 6 | Use subject in log messages | Full sentence when there's an actor: `A could not do B`; omit subject when the program itself is the actor: `Could not do B` |
| 7 | Sanitize/desensitize logs | Never output passwords, keys, phone numbers, IP addresses, etc. |
| 8 | No line breaks in log messages | Single-line only for readability |
| 9 | No useless information | Avoid drowning important info in noise |
| 10 | Be accurate and comprehensive | Strive to locate problems from logs alone |
| 11 | Error logs must include full context | Complete input/output, key variable values, etc. |
| 12 | Use Warn for user input errors | Warn and Error have different alerting strategies; Warn avoids frequent alerts |
| 13 | Log statements must not panic | e.g., `klog.V(4).InfoS("connection error", "op", t.Op, "url", t.URL, "error", t.Err)` will panic if `t` is nil |
| 14 | No string concatenation; use placeholders | e.g., `klog.V(4).InfoS("got login token", "token", rp.Token)` -- structured KV, clearer format |
| 15 | Do NOT use Fatal level | Fatal calls `os.Exit(255)`. If exit is needed, log at Error first, then call `os.Exit(255)` explicitly |
| 16 | Do NOT use Panic level | Causes program panic and instability. Return and handle errors instead |
| 17 | Retain production logs for at least 15 days | Anomalies often occur on a weekly frequency |
| 18 | Continuously optimize log output | Review logs during debugging; if localization takes too long, logs need improvement |
| 19 | Error key must be named `error` | In structured logging, the key for error values must always be `error` |

**Note on capitalization**: Log messages must start with a lowercase letter for compactness and consistency. A trailing period is not allowed; question marks (`?`) and exclamation marks (`!`) are acceptable but not recommended.

**Common useless log patterns**:
- Splitting what could be one log entry into multiple entries
- Printing useless stack traces for expected, handled exceptions
- "Temporary" debug logs left in code

**Insufficient logging patterns**:
- Cannot locate problems from logs alone -- need to add temporary logs and re-request
- Cannot determine if background tasks are executing as expected
- Cannot determine state of in-memory data structures
- Cannot determine if exception handling logic (e.g., retries) is working
- Cannot determine if startup configuration loaded correctly

---

## Recommended Rules (建议规范)

| # | Rule | Details |
|---|---|---|
| 1 | Follow basic logging principles | Concise, easy to understand, easy to search, with troubleshooting context |
| 2a | Failure log format | `failed to <verb> + <something>`, e.g., `log.Errorw(err, "failed to initialize casbin adapter")` |
| 2b | Success log format | `<verb> + <something>`, e.g., `log.Infow("initialize idempotent success")` |
| 3 | Shared libraries return errors only | Libraries (e.g., `pkg/db`) should not log -- they may be used in CLI tools or other projects with different log formats |
| 4 | Log errors at the original occurrence | Prevents missing input params at upper layers and avoids missed logging |
| 5 | Log both success and failure during initialization | Startup-blocking errors should panic and log FATAL |
| 6 | Use type-appropriate format verbs | Known types: use specific format (`%d`, `%s`, etc.); unknown: `%v`; structs: `%+v` (note: pointer fields in structs print addresses, log separately) |

---

## Log Level Selection (日志级别选择)

| Level | Description | Alert Level |
|---|---|---|
| **Debug** | Detailed debug info (e.g., full HTTP request/response bodies). High volume, impacts performance. Disable in production. | None |
| **Info** | Useful operational info. Not too much, not too little -- meet needs. Default production level. Avoid in tight loops. | None |
| **Warn** | Expected errors that have been handled, won't affect core functionality. Business-level warnings. | Lark (instant message) |
| **Error** | Program execution errors affecting results (request failures, resource creation failures, etc.). Log every error. | Lark + Phone |
| **Panic** | Rarely used. When error stack is needed, or defer-based error handling for severe errors. | Lark + Phone |
| **Fatal** | Highest severity. Program cannot continue (system-level errors). Rarely used. | Lark + Phone |

### Log Level Decision Architecture (日志级别判定决策树)

```yaml
Log_Level_Decision_Architecture:
  Title: Logging Level Decision Tree & Specification
  Description: Select log level based on "error occurrence", "impact scope", and "system recoverability"

  Severity_Gradient:
    Description: Severity from low to high
    Order:
      1: Debug (lowest)
      2: Info
      3: Warn
      4: Error
      5: Panic
      6: Fatal (highest)

  Decision_Tree:
    1_No_Error:
      Condition: No error occurred
      Branches:
        - Requirement: Dev/debug only
          Log_Level: Debug
          Severity: Low (Level 1)
          Usage: Detailed context for development, local debugging, troubleshooting

        - Requirement: Production audit needed
          Log_Level: Info
          Severity: Low-Medium (Level 2)
          Usage: Key nodes, request flows, business state in production

    2_Error_Occurred:
      Condition: Error occurred
      Branches:
        - Impact: Minimal / temporary
          Log_Level: Warn
          Severity: Medium (Level 3)
          Usage: Potential risks or non-fatal issues (degradation triggers, auto-retry success, config defaults used)

        - Impact: Limited / single request
          Log_Level: Error
          Severity: High (Level 4)
          Usage: Single API request failure or partial functionality error, but process remains stable

        - Impact: Definitely severe
          Sub_Branches:
            - System_State: Can run with defer handling
              Log_Level: Panic
              Severity: Critical (Level 5)
              Usage: Panic triggers goroutine crash, but recoverable via defer/recover

            - System_State: Cannot run at all
              Log_Level: Fatal
              Severity: Maximum (Level 6)
              Usage: Unrecoverable fatal errors (corrupt DB config, critical port occupied), program calls os.Exit(1)

  LLM_Rule_Engine:
    Input_Context: "Based on code execution result and error handling logic"
    Output_Log_Level:
      - IF "No Error" AND "Dev-only" -> Debug
      - IF "No Error" AND "Production Audit" -> Info
      - IF "Recoverable Error/Warning" -> Warn
      - IF "Single Request Failed" -> Error
      - IF "Goroutine Panic/Recoverable Crisis" -> Panic
      - IF "Process Termination/Unrecoverable" -> Fatal
```

---

## When to Log (日志打印时机)

### Recommended Logging Points

| Scenario | Guidance |
|---|---|
| **Program configuration** | Log startup parameters to confirm expected configuration was loaded |
| **Network communication** | Log Info level before sending requests and after receiving results. When calling third-party services, log request/response bodies and URLs to help their team reproduce issues. Be cautious with large payloads |
| **Branch statements** | Log which code branch was taken to determine next-hop for troubleshooting |
| **Write operations** | Must log write operations -- most likely to cause serious business failures |
| **Unexpected execution paths** | Log when the program reaches a state different from expectations (e.g., expected Running but got Pending) |
| **Scheduled background tasks** | Log start time, end time, and results (e.g., how many cache entries updated) |
| **Key business flow nodes** | Log at critical nodes in complex business flows (e.g., items being exchanged) |
| **Data state changes** | Log when state transitions (e.g., order from Created to Paid) |
| **Original error occurrence point** | Log at the earliest point where the error originates. Upper layers can add context when wrapping. Example below |

```go
package main

import (
    "flag"
    "fmt"

    "github.com/golang/glog"
)

func main() {
    flag.Parse()
    defer glog.Flush()

    if err := loadConfig(); err != nil {
        glog.Error(err)
    }
}

func loadConfig() error {
    return decodeConfig() // directly return
}

func decodeConfig() error {
    if err := readConfig(); err != nil {
        return fmt.Errorf("could not decode configuration data for user %s: %v", "colin", err) // add necessary context: user name
    }

    return nil
}

func readConfig() error {
    glog.Errorf("read: end of input")
    return fmt.Errorf("read: end of input")
}
```

By logging at the original error point, we can easily trace to the root cause and add context at upper layers. This also avoids duplicate log entries.

When calling third-party package functions that error, log the error:

```go
if err := os.Chdir("/root"); err != nil {
    log.Errorf("change dir failed: %v", err)
}
```

### When NOT to Log

| Scenario | Guidance |
|---|---|
| **Inside loops** | If the loop has many iterations, logging inside produces excessive output. Record key points inside, summarize outside |
| **High-QPS endpoints** | Be selective or minimize logging to avoid performance degradation and CPU load |

---

## Log Level Configuration (日志级别设置规范)

| Environment / Phase | Log Level |
|---|---|
| Just launched / initial deployment | Debug |
| Stable production (after running well) | Info |
| Test / Development | Debug |

---

## Log Format Configuration (日志格式设置规范)

| Environment | Format |
|---|---|
| Production | JSON (for log collection tools) |
| Development / Test | TEXT or JSON (as needed) |

---

## Log Package Selection (日志包选择)

| Scenario | Package |
|---|---|
| Kubernetes ecosystem, declarative architecture, `klog` already in dependencies | `k8s.io/klog/v2` (use `klog.InfoS` for structured output). See `harness convention klog` |
| All other cases | `log/slog`. See `harness convention slog` |
| Migration from `zap`/`logrus`/`zerolog` | Migrate to `log/slog` (standard library) for non-K8s components — one structured logging API, no third-party dependency |
| Production log format | Always structured JSON output (for log collection tools); TEXT is for development only |

### Prohibited Logging Practices (禁止的日志实践)

| # | Rule |
|---|---|
| 1 | NEVER use `fmt.Println` / `fmt.Printf` for production logging — use `slog` (or `klog` in K8s components) |
| 2 | NEVER log to stdout as a substitute for diagnostics — logs go to stderr; stdout is reserved for program output |
