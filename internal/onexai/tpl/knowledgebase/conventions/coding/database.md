---
use: database
title: Database Access Conventions
short: 'Get database access conventions: transactions, connection management, and migration strategies'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Database Access Conventions (Go 数据库访问规范)

Database access is one of the most common and error-prone areas in backend development. Following consistent patterns for querying, transactions, connection management, and migrations prevents data corruption, performance degradation, and security vulnerabilities.

## Why Database Conventions Matter

| Problem | Description |
|---|---|
| SQL injection | User input concatenated into queries exposes the database to attack |
| Connection exhaustion | Unbounded or leaked connections starve other requests |
| Lost updates | Missing transaction isolation allows concurrent writes to overwrite each other |
| N+1 queries | Fetching related data in a loop generates exponential database load |
| Migration drift | Unversioned schema changes cause inconsistencies across environments |
| ORM misuse | Bare GORM in business code leaks query details and makes testing hard — always go through the store abstraction |

---

## Core Principles (强制)

| # | Rule | Details |
|---|---|---|
| 1 | Always use parameterized queries | Never concatenate user input into SQL strings |
| 2 | Prefer `sqlx` or `pgx` over raw `database/sql` | Struct scanning eliminates manual field mapping |
| 3 | Use GORM as the ORM | Standard ORM is GORM, accessed via `onexstack/onexstack/pkg/store` (generic abstraction). Avoid bare `*gorm.DB` in business code |
| 4 | Always use `*Context` variants | `QueryContext`, `ExecContext` respect deadlines and cancellation |
| 5 | Limit connection pool size | Configure `MaxOpenConns`, `MaxIdleConns`, `ConnMaxLifetime` |
| 6 | Use migrations for schema changes | golang-migrate, Atlas, or Flyway — never manual DDL |
| 7 | Handle `sql.ErrNoRows` explicitly | It's a sentinel, not an error to blindly wrap |
| 8 | Close `rows` immediately | Use `defer rows.Close()` after checking for error |
| 9 | Use allow-listed column names for dynamic queries | Never inject user-provided column names directly |

---

## Parameterized Queries

```go
// ✗ Critical — SQL injection vulnerability
query := "SELECT * FROM users WHERE name = '" + userName + "'"
rows, err := db.Query(query)

// ✓ Good — parameterized query
rows, err := db.Query("SELECT * FROM users WHERE name = ?", userName)

// ✓ Good — dynamic IN clause with parameterized placeholders
func FindByIDs(ctx context.Context, db *sql.DB, ids []int64) ([]User, error) {
    if len(ids) == 0 {
        return nil, nil
    }
    placeholders := make([]string, len(ids))
    args := make([]any, len(ids))
    for i, id := range ids {
        placeholders[i] = "?"
        args[i] = id
    }
    query := fmt.Sprintf("SELECT id, name FROM users WHERE id IN (%s)",
        strings.Join(placeholders, ","))
    rows, err := db.QueryContext(ctx, query, args...)
    // ... scan rows
}

// ✓ Good — allow-listed column names for dynamic ORDER BY
var allowedColumns = map[string]bool{"id": true, "name": true, "created_at": true}

func ListUsers(ctx context.Context, db *sql.DB, orderBy string) ([]User, error) {
    if !allowedColumns[orderBy] {
        return nil, fmt.Errorf("invalid order column: %s", orderBy)
    }
    query := fmt.Sprintf("SELECT id, name FROM users ORDER BY %s", orderBy)
    rows, err := db.QueryContext(ctx, query)
    // ... scan rows
}
```

---

## Struct Scanning

```go
// ✓ Good — sqlx struct scanning
type User struct {
    ID        int64     `db:"id"`
    Name      string    `db:"name"`
    CreatedAt time.Time `db:"created_at"`
}

func FindUser(ctx context.Context, db *sqlx.DB, id int64) (*User, error) {
    var user User
    err := db.GetContext(ctx, &user, "SELECT id, name, created_at FROM users WHERE id = ?", id)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            return nil, ErrNotFound
        }
        return nil, fmt.Errorf("failed to query user: %w", err)
    }
    return &user, nil
}
```

---

## Transactions

```go
// ✓ Good — transaction with proper error handling
func TransferFunds(ctx context.Context, db *sqlx.DB, from, to int64, amount float64) error {
    tx, err := db.BeginTxx(ctx, nil)
    if err != nil {
        return fmt.Errorf("failed to begin transaction: %w", err)
    }
    defer tx.Rollback() // no-op after Commit, safe to call

    if _, err := tx.ExecContext(ctx,
        "UPDATE accounts SET balance = balance - ? WHERE id = ? AND balance >= ?",
        amount, from, amount); err != nil {
        return fmt.Errorf("failed to debit account %d: %w", from, err)
    }

    if _, err := tx.ExecContext(ctx,
        "UPDATE accounts SET balance = balance + ? WHERE id = ?",
        amount, to); err != nil {
        return fmt.Errorf("failed to credit account %d: %w", to, err)
    }

    return tx.Commit()
}
```

---

## Connection Pool Configuration

```go
// ✓ Good — production connection pool settings
db.SetMaxOpenConns(25)                 // limit total connections
db.SetMaxIdleConns(10)                 // keep idle connections ready
db.SetConnMaxLifetime(5 * time.Minute) // recycle connections periodically
db.SetConnMaxIdleTime(1 * time.Minute) // close idle connections
```

---

## NULLable Columns

```go
// ✓ Good — use sql.Null* types for nullable columns
type User struct {
    ID    int64          `db:"id"`
    Name  string         `db:"name"`
    Bio   sql.NullString `db:"bio"`   // may be NULL in database
    Email *string        `db:"email"` // alternative: pointer to string
}
```

---

## Migrations

Use a dedicated migration tool. Never hand-edit production schemas:

```bash
# golang-migrate example
migrate create -ext sql -dir db/migrations -seq create_users_table
migrate -path db/migrations -database "$DATABASE_URL" up
```

Migration files must be:
- Versioned sequentially (no timestamps alone — use sequence numbers)
- Reversible (every `up` has a corresponding `down`)
- Immutable after being applied to any environment
- Checked into version control alongside application code

---

## Batch Operations

```go
// ✓ Good — batch insert with prepared statement
func BulkInsertUsers(ctx context.Context, db *sql.DB, users []User) error {
    tx, err := db.BeginTx(ctx, nil)
    if err != nil {
        return err
    }
    defer tx.Rollback()

    stmt, err := tx.PrepareContext(ctx,
        "INSERT INTO users (name, email) VALUES (?, ?)")
    if err != nil {
        return err
    }
    defer stmt.Close()

    for _, u := range users {
        if _, err := stmt.ExecContext(ctx, u.Name, u.Email); err != nil {
            return err
        }
    }
    return tx.Commit()
}
```

---

## Error Handling

```go
// ✓ Good — explicit sql.ErrNoRows handling
user, err := FindUser(ctx, db, id)
if err != nil {
    if errors.Is(err, sql.ErrNoRows) {
        return nil, errno.ErrUserNotFound
    }
    return nil, fmt.Errorf("failed to find user: %w", err)
}
```

---

## Library Choice Guidance

| Library | When to use |
|---|---|
| `database/sql` | Simple apps, few queries |
| `sqlx` | Complex queries, reports — struct scanning + raw SQL |
| `pgx` | PostgreSQL-specific features (COPY, listen/notify) |
| GORM (via `pkg/store`) | **Recommended** — standard ORM for CRUD; use the `onexstack/pkg/store` generic abstraction |

---

## Using GORM

The standard ORM is **GORM**. onexstack's data layer (`pkg/db`, `pkg/store`, `pkg/authn/authz`, `pkg/watch`) is GORM-based, and `onexstack-reuse-principle` mandates reusing these packages. Follow these rules:

- **Conventional CRUD** → `onexstack/onexstack/pkg/store` generic abstraction (`store.NewStore[T]` + `where` conditions). Business code never touches `*gorm.DB` directly.
- **Complex queries / reports / fine control** → `sqlx` / `pgx` raw SQL, not ORM query-building.
- **Business code must not depend on bare `*gorm.DB`** — keep it behind the store abstraction.

```go
import (
    "github.com/onexstack/onexstack/pkg/store"
    "github.com/onexstack/onexstack/pkg/store/where"
)

type userStore struct {
    store *store.Store[model.User]
}

func (s *userStore) Create(ctx context.Context, u *model.User) error {
    return s.store.Create(ctx, u)
}

func (s *userStore) Get(ctx context.Context, id string) (*model.User, error) {
    return s.store.Get(ctx, where.F("id", id))
}

func (s *userStore) List(ctx context.Context, page, pageSize int) (int64, []*model.User, error) {
    return s.store.List(ctx, where.P(page, pageSize).F("status", "active"))
}
```

---

## Common Mistakes

| Mistake | Fix |
|---|---|
| SQL concatenation with user input | Always use `?` placeholders |
| Not closing `rows` | `defer rows.Close()` after error check |
| Ignoring `sql.ErrNoRows` | Handle explicitly; it's not a wrapping error |
| Unbounded connection pool | Set `MaxOpenConns` and `MaxIdleConns` |
| Gargantuan transactions | Keep transactions short; no external calls inside |
| `SELECT *` in production code | List explicit columns for stability |
| No context propagation | Use `QueryContext`/`ExecContext` always |

> **Level:** 强制 (Mandatory). Database access patterns directly affect correctness, performance, and security. These rules must be followed in all projects that interact with databases.
