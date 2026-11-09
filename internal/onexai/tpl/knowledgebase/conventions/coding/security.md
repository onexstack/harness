---
use: security
title: Security Conventions
short: 'Get Go security conventions: input validation, SQL/command injection prevention, and secure defaults'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Security Conventions (Go 安全编码规范)

Security in Go follows the principle of **defense in depth**: protect at multiple layers, validate all inputs, use secure defaults, and leverage the standard library's security-aware design. Go's type system provides some inherent protections, but vigilance is still required.

## Why Security Conventions Matter

| Problem | Description |
|---|---|
| SQL injection | User input concatenated into queries allows data exfiltration or destruction |
| Command injection | Unsanitized input in shell commands enables arbitrary code execution |
| XSS attacks | Unescaped user content in web output executes attacker scripts in browsers |
| Path traversal | `../../../etc/passwd` escapes allowed directories, exposing sensitive files |
| Broken cryptography | Weak algorithms, missing IVs, or non-cryptographic randomness expose data |
| Credential leaks | Hardcoded keys/tokens in source code or logs are trivially exploited |
| Integer overflow | Unchecked numeric conversions lead to memory corruption or auth bypass |

---

## Security Thinking Model

Before writing or reviewing code, ask three questions:

1. **What are the trust boundaries?** — Where does untrusted data enter the system? (HTTP requests, file uploads, environment variables, database rows written by other services)
2. **What can an attacker control?** — Which inputs flow into sensitive operations? (SQL queries, shell commands, HTML output, file paths, cryptographic operations)
3. **What is the blast radius?** — If this defense fails, what's the worst outcome? (Data leak, RCE, privilege escalation, denial of service)

---

## Quick Reference — Threat-to-Defense Mapping

| Severity | Vulnerability | Defense | Standard Library Solution |
|---|---|---|---|
| Critical | SQL Injection | Parameterized queries separate data from code | `database/sql` with `?` placeholders |
| Critical | Command Injection | Pass args separately, never via shell concatenation | `exec.Command` with separate args |
| High | XSS | Auto-escaping renders user data as text, not HTML/JS | `html/template`, NOT `text/template` |
| High | Path Traversal | Scope untrusted file access to an allowed root | Go 1.24+: `os.Root`. Pre-1.24: `filepath.IsLocal` + `filepath.Rel` |
| Medium | Timing Attacks | Constant-time comparison avoids byte-by-byte leaks | `crypto/subtle.ConstantTimeCompare` |
| High | Crypto Issues | Use vetted algorithms; never roll your own | `crypto/aes`, `crypto/rand` |
| Medium | HTTP Security | TLS + security headers prevent downgrade attacks | `net/http`, configure `TLSConfig` |
| High | Race Conditions | Protect shared state to prevent data corruption | `sync.Mutex`, channels, avoid shared state |

---

## Injection Prevention (强制)

### SQL Injection

```go
// ✗ Critical — SQL concatenation with user input
query := "SELECT * FROM users WHERE name = '" + userName + "'"
rows, err := db.Query(query)

// ✓ Good — parameterized query
rows, err := db.Query("SELECT * FROM users WHERE name = ?", userName)

// ✓ Good — for dynamic IN clauses, build placeholders
ids := []int{1, 2, 3}
placeholders := make([]string, len(ids))
args := make([]any, len(ids))
for i, id := range ids {
    placeholders[i] = "?"
    args[i] = id
}
query := fmt.Sprintf("SELECT * FROM users WHERE id IN (%s)", strings.Join(placeholders, ","))
```

### Command Injection

```go
// ✗ Critical — shell concatenation
cmd := exec.Command("sh", "-c", "grep "+userInput+" /var/log/app.log")

// ✓ Good — separate args, no shell
cmd := exec.Command("grep", userInput, "/var/log/app.log")
```

### XSS Prevention

```go
// ✗ Bad — text/template does NOT escape HTML
import "text/template"

// ✓ Good — html/template auto-escapes based on context
import "html/template"
t.Execute(w, userContent) // safe: auto-escapes for HTML, JS, CSS, URL contexts
```

---

## Cryptography (强制)

| Rule | Details |
|---|---|
| Use `crypto/rand` for randomness | Never `math/rand` for keys, tokens, or passwords |
| AES-GCM for symmetric encryption | Authenticated encryption with built-in integrity check |
| Argon2id for password hashing | Memory-hard algorithm, resistant to GPU attacks |
| Constant-time comparison | `crypto/subtle.ConstantTimeCompare` for tokens, HMACs |
| NEVER implement your own crypto | Use `crypto/*` and `golang.org/x/crypto/*` |
| Rotate keys | Hardcode no key lifetimes; build rotation into the design |

```go
// ✓ Good — crypto/rand for tokens
import "crypto/rand"

func GenerateToken() (string, error) {
    b := make([]byte, 32)
    if _, err := rand.Read(b); err != nil {
        return "", err
    }
    return hex.EncodeToString(b), nil
}

// ✗ Bad — math/rand is NOT cryptographically secure
import "math/rand"
token := fmt.Sprintf("%d", rand.Int63())
```

---

## Filesystem Safety (强制)

```go
// ✓ Good — Go 1.24+ os.Root prevents path traversal
root, _ := os.OpenRoot("/var/app/data")
defer root.Close()
f, err := root.Open(userProvidedPath) // confined to /var/app/data

// ✓ Good — pre-Go 1.24 path validation
func SafeReadFile(baseDir, userPath string) ([]byte, error) {
    fullPath := filepath.Join(baseDir, userPath)
    if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(baseDir)+string(os.PathSeparator)) {
        return nil, errors.New("path traversal detected")
    }
    return os.ReadFile(fullPath), nil
}
```

---

## Secrets Management (强制)

| Rule | Details |
|---|---|
| NEVER hardcode secrets | No API keys, passwords, tokens in source code |
| Use environment variables | Secrets injected at deploy time |
| Use secret manager | Vault, AWS Secrets Manager, GCP Secret Manager for production |
| Redact secrets from logs | Never log keys, tokens, passwords, phone numbers, IPs |
| `.gitignore` sensitive files | `.env`, `*.pem`, `credentials.json` |

```go
// ✓ Good — secret from environment variable
apiKey := os.Getenv("API_KEY")
if apiKey == "" {
    log.Fatal("API_KEY environment variable is required")
}

// ✗ Bad — hardcoded secret
const apiKey = "sk-abc123def456" // THIS WILL BE IN GIT HISTORY FOREVER
```

---

## Network & Web Security (强制)

```go
// ✓ Good — production HTTP server with secure defaults
server := &http.Server{
    Addr:         ":8443",
    ReadTimeout:  15 * time.Second,
    WriteTimeout: 15 * time.Second,
    IdleTimeout:  60 * time.Second,
    TLSConfig: &tls.Config{
        MinVersion: tls.VersionTLS13,          // TLS 1.3 only
        CurvePreferences: []tls.CurveID{tls.X25519}, // secure curve
    },
}
```

---

## Security Tooling

```bash
# Vulnerability scanning (mandatory in CI)
go tool govulncheck ./...

# Static analysis with security focus
gosec ./...

# Race detection (mandatory in CI)
go test -race ./...

# Fuzz testing for parsers and input handlers
go test -fuzz=Fuzz ./...
```

---

## Code Review Security Checklist

Before approving code, verify:
- [ ] All SQL uses parameterized queries (no string concatenation)
- [ ] No user input reaches shell commands
- [ ] HTML output uses `html/template`
- [ ] File paths are validated against traversal
- [ ] `crypto/rand` is used for all cryptographic randomness
- [ ] No hardcoded secrets, keys, or credentials
- [ ] TLS is configured with secure minimums
- [ ] Logs redact sensitive data (PII, tokens, keys)
- [ ] Integer conversions are bounds-checked
- [ ] Govulncheck passes with zero known vulnerabilities

---

## Threat Modeling

Apply STRIDE to every trust boundary: **S**poofing, **T**ampering, **R**epudiation, **I**nformation Disclosure, **D**enial of Service, **E**levation of Privilege. Score each threat using DREAD (Damage, Reproducibility, Exploitability, Affected users, Discoverability) to prioritize remediation.

> **Level:** 强制 (Mandatory). Security is not a feature — it is a property of every line of code. These rules apply to all projects that handle user data, network I/O, or authentication.
