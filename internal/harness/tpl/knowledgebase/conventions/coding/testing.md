---
use: testing
title: Testing Conventions
short: 'Get Go testing conventions: table-driven tests, coverage, and test naming'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Testing Conventions (Go 测试规范)

Tests are executable specifications. They constrain behavior, prevent regressions, and document expected usage. Well-written tests enable confident refactoring and rapid iteration.

## Why Testing Conventions Matter

| Problem | Description |
|---|---|
| Missing edge cases | Only happy-path coverage leaves bugs undiscovered |
| Flaky tests | Non-deterministic tests erode trust in the test suite |
| Goroutine leaks in tests | Tests pass but leak goroutines that cascade into other tests |
| Order-dependent tests | Tests that rely on execution order are fragile and non-parallelizable |
| Testing implementation, not behavior | Tests break on every refactor even when behavior is unchanged |

---

## Best Practices Summary (强制)

| # | Rule | Details |
|---|---|---|
| 1 | Table-driven tests MUST use named subtests | Every case needs a `name` field passed to `t.Run` |
| 2 | Integration tests MUST use build tags | `//go:build integration` to separate from unit tests |
| 3 | Tests MUST be independently runnable | No dependence on execution order |
| 4 | Independent tests SHOULD use `t.Parallel()` | When possible to speed up test suite |
| 5 | NEVER test implementation details | Test observable behavior and public API contracts |
| 6 | Goroutines MUST be leak-checked | Use `goleak.VerifyTestMain` in `TestMain` |
| 7 | Mock interfaces, not concrete types | Enables dependency substitution |
| 8 | Test file naming: one `_test.go` per source file | `foo.go` → `foo_test.go`. Exception: benchmarks may live in a separate `foo_bench_test.go` (see `harness convention benchmark`) |
| 9 | Test functions MUST appear in source-file order | Match the order of functions in the source file |
| 10 | Run tests with `-race` in CI | Catch data races automatically |

---

## Test File Conventions

```go
// ✓ Good — internal test (white-box, access unexported)
// File: user_test.go
package userservice

// ✓ Good — external test (black-box, public API only)
// File: user_test.go
package userservice_test
```

Name the test file after the source file, not the function under test:

```
// ✓ Good — one test file per source file
handler.go       -> handler_test.go

// ✗ Bad — test file named after individual function
handler.go       -> create_user_test.go // wrong: should be handler_test.go
```

---

## Table-Driven Tests

Table-driven tests are the idiomatic Go way to test multiple scenarios. Always name each test case.

```go
func TestCalculatePrice(t *testing.T) {
    tests := []struct {
        name      string
        quantity  int
        unitPrice float64
        expected  float64
    }{
        {
            name:      "single_item",
            quantity:  1,
            unitPrice: 10.0,
            expected:  10.0,
        },
        {
            name:      "bulk_discount_100_items",
            quantity:  100,
            unitPrice: 10.0,
            expected:  900.0,
        },
        {
            name:      "zero_quantity",
            quantity:  0,
            unitPrice: 10.0,
            expected:  0.0,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got := CalculatePrice(tt.quantity, tt.unitPrice)
            if got != tt.expected {
                t.Errorf("CalculatePrice(%d, %.2f) = %.2f, want %.2f",
                    tt.quantity, tt.unitPrice, got, tt.expected)
            }
        })
    }
}
```

---

## Test Naming Conventions

```go
func TestAdd(t *testing.T) { ... }               // function test
func TestUserService_CreateUser(t *testing.T) { ... } // method test (type_method)
func BenchmarkAdd(b *testing.B) { ... }          // benchmark
func ExampleAdd() { ... }                        // example (must print // Output:)
func FuzzAdd(f *testing.F) { ... }               // fuzz test
```

---

## Common Pitfall: Assert Scope Leaking

Never create a testify `assert`/`require` instance in the parent test and reuse it inside `t.Run` closures. The assert instance captures the parent's `*testing.T`, so failures are attributed to the parent, not the subtest:

```go
// ✗ Wrong — assert bound to parent's t, failure attribution lost
func TestCalculatePrice(t *testing.T) {
    is := assert.New(t)

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            is.Equal(tt.expected, got) // failure attributed to parent test!
        })
    }
}

// ✓ Good — assert created inside each subtest
func TestCalculatePrice(t *testing.T) {
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            is := assert.New(t) // correctly scoped
            is.Equal(tt.expected, got)
        })
    }
}
```

---

## Goroutine Leak Detection

```go
// ✓ Good — detect leaked goroutines in TestMain
func TestMain(m *testing.M) {
    goleak.VerifyTestMain(m)
}
```

---

## Integration Tests

```go
//go:build integration

package userservice_test

func TestCreateUser_Integration(t *testing.T) {
    // requires database, external services
}
```

Run with:
```bash
go test -tags=integration ./...
```

---

## Code Coverage

```bash
# Generate coverage profile
go test -coverprofile=coverage.out ./...

# View coverage by function
go tool cover -func=coverage.out

# Open HTML coverage report
go tool cover -html=coverage.out
```

Coverage targets:
- Unit tests: aim for **≥80%** on business logic packages
- Integration tests: cover critical paths end-to-end
- Coverage alone is not quality — focus on edge cases, not line counts

---

## Benchmarks

```go
// Go 1.24+ — b.Loop() replaces the for i := 0; i < b.N; i++ pattern
func BenchmarkProcess(b *testing.B) {
    data := setup()
    for b.Loop() {
        Process(data)
    }
}
```

---

## Fuzzing

```go
func FuzzParseInput(f *testing.F) {
    f.Add("hello") // seed corpus
    f.Fuzz(func(t *testing.T, input string) {
        result, err := ParseInput(input)
        if err != nil {
            t.Skip() // invalid inputs are expected
        }
        // Verify invariants of valid results
        if result == nil {
            t.Fatal("expected non-nil result for valid input")
        }
    })
}
```

---

## CI Enforcement

```bash
# Standard test run
go test -race -shuffle=on -count=1 ./...

# Integration tests
go test -race -tags=integration ./...

# With coverage
go test -race -coverprofile=coverage.out ./...
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| Tests depend on execution order | Make each test independent; use subtests |
| Time-dependent tests (flaky) | Use `testing/synctest` (Go 1.25+) or inject time as dependency |
| Testing unexported internals | Test through the public API |
| No cleanup after test | Use `t.Cleanup()` for resource teardown |
| Giant monolithic test tables | Split by behavior under test (happy path, errors, edge cases) |
| Skipping `-race` in CI | Always run with race detection |
| Ignoring goroutine leaks | Use `goleak` in TestMain |

> **Level:** 强制 (Mandatory). Tests are the safety net for your codebase. These conventions ensure tests are reliable, maintainable, and effective at catching regressions.
