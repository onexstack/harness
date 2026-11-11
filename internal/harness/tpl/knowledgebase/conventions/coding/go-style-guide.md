---
use: coding
title: Go Coding Standard
short: 'Get the full Go coding standard: formatting, naming, imports, functions, packages, testing, and best practices'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Coding Style Guide (Go 编码规范)

A comprehensive Go coding standard covering 11 categories, derived from Go official conventions, community best practices, and practical experience.

> **注意**: 本文件为较早的历史遗留规范，部分规则已被拆分为专项规范（`harness convention concurrency`、`context`、`testing`、`logging`、`error-return`、`structs-interfaces` 等）。当本文件与专项规范冲突时，以专项规范为准。

---

## 1. Code Style (代码风格)

### 1.1 Code Formatting

| Rule | Detail |
|---|---|
| Use `gofmt` | All code must be formatted with `gofmt` |
| Spaces around operators | Leave space between operators and operands |
| Max line length: 120 chars | With exceptions for imports, auto-generated code, and tagged struct fields |
| Max file length: 800 lines | |
| Max function length: 80 lines | |

### 1.2 Import Rules

| Rule | Detail |
|---|---|
| Use `goimports` | Configure editor to run `goimports` on save |
| No relative paths | e.g., DO NOT use `import ../util/net` |
| Use import aliases | When package name doesn't match the last directory segment, or when names conflict |

```go
// bad
"github.com/dgrijalva/jwt-go/v4"

// good
jwt "github.com/golang-jwt/jwt/v5"
```

- Group imports by: standard library, third-party, anonymous (with comment), internal packages.

```go
import (
    // Go standard library
    "fmt"

    // Third-party packages
    "github.com/spf13/cobra"
    "github.com/spf13/viper"
    "gorm.io/gorm"

    // Anonymous package group — with explanation
    // import mysql driver
    _ "gorm.io/driver/mysql"

    // Internal packages
    v1 "github.com/example/myproject/api/apiserver/v1"
    metav1 "github.com/example/myproject/apimachinery/pkg/meta/v1"
    "github.com/example/myproject/pkg/cli/genericclioptions"
)
```

### 1.3 Declaration, Initialization, and Definition

| Rule | Detail |
|---|---|
| Use `var` block for multiple variables | At function start, or externally (never `:=` at package scope) |

```go
var (
    Width  int
    Height int
)
```

| Rule | Detail |
|---|---|
| Use `&T{}` over `new(T)` | Matches struct initialization style |

```go
// bad
sptr := new(T)
sptr.Name = "bar"

// good
sptr := &T{Name: "bar"}
```

| Rule | Detail |
|---|---|
| Multi-line struct declaration and initialization | Always use multi-line format |

```go
type User struct{
    Username  string
    Email     string
}

user := User{
    Username: "colin",
    Email: "colin404@foxmail.com",
}
```

| Rule | Detail |
|---|---|
| Group similar declarations | Same applies to const, var, and type |

```go
// bad
import "a"
import "b"

// good
import (
    "a"
    "b"
)
```

| Rule | Detail |
|---|---|
| Preallocate container capacity | Specify capacity when known |

```go
v := make(map[int]string, 4)
v := make([]string, 0, 4)
```

| Rule | Detail |
|---|---|
| Omit type when obvious | At package level, don't specify type if expression type matches |

```go
// bad
var _s string = F()

func F() string { return "A" }

// good
var _s = F()
// F already declares it returns string, no need to repeat

func F() string { return "A" }
```

| Rule | Detail |
|---|---|
| Prefix unexported top-level const/var with `_` | Indicates package-private |

```go
// bad
const (
    defaultHost = "127.0.0.1"
    defaultPort = 8080
)

// good
const (
    _defaultHost = "127.0.0.1"
    _defaultPort = 8080
)
```

| Rule | Detail |
|---|---|
| Embedded types at top of struct | e.g., `mutex` at field list top, separated by blank line from regular fields |

```go
// bad
type Client struct {
    version int
    http.Client
}

// good
type Client struct {
    http.Client

    version int
}
```

| Rule | Detail |
|---|---|
| Always use field names in struct initialization | Never rely on positional fields |

```go
// bad
params := request.Params{
    "http://example.com",
    "POST",
    map[string]string{"Authentication": "someToken"}
    someStruct,
}

// good
params := request.Params{
    URL: "http://example.com",
    Method: "POST",
    Headers: map[string]string{"Authentication": "someToken"}
    Body: someStruct,
}
```

| Rule | Detail |
|---|---|
| JSON-serialized struct fields must be exported + tagged | Capitalize first letter AND add json tag |

```go
// good
type Position struct {
    X int `json:"x"`
    Y int `json:"y"`
    Z int `json:"z"`
}
type Student struct {
    Name string `json:"name"`
    Sex string `json:"sex"`
    Age int `json:"age"`
    Posi Position `json:"position"`
}

// bad — serializes but no json tag (uses default capitalization)
type Position struct {
    X int
    Y int
    Z int
}
type Student struct {
    Name string
    Sex string
    Age int
    Pos Position
}
```

| Rule | Detail |
|---|---|
| Direct bool judgment | Do not compare bool with `true`/`false` |

```go
// good
if flag  {
    // do something
}
if !flag  {
    // do something
}

// bad
if flag == true {
}
if flag == false {
}
```

| Rule | Detail |
|---|---|
| Max `for` loop nesting: 3 levels | Deeper nesting harms readability and performance |

| Rule | Detail |
|---|---|
| Avoid `new` keyword | Use `&MyStruct{}` instead |

```go
// bad
s := new(MyStruct)

// good
s := &MyStruct{}
```

### 1.4 Error Handling

**Principle**: Never discard errors. If current method cannot handle, propagate upward. Reference: [handle-errors](https://github.com/golang/go/wiki/CodeReviewComments#handle-errors)

| Rule | Detail |
|---|---|
| Use `errors.New` for simple errors | Use `fmt.Errorf` when formatting is needed |
| Use `%w` in `fmt.Errorf` | Wraps error into the error chain |

```go
// good
list, _, err := c.GetBytes(cache.Subkey(a.actionID, "srcfiles"))
if err != nil {
    return fmt.Errorf("reading srcfiles list: %w", err)
}
```

| Rule | Detail |
|---|---|
| Use `errors.Is` not `==` | Can determine if any error in the chain matches |
| Use `errors.As` for specific error types | Extracts a specific error from the chain |
| Handle or explicitly ignore error returns | For `defer xx.Close()`, explicit handling is not required |

```go
func load() error {
    // normal code
}

// bad
load()

// good
_ = load()
```

| Rule | Detail |
|---|---|
| error must be the last return parameter | When multiple return values exist |

```go
// bad
func load() (error, int) {
    // normal code
}

// good
func load() (int, error) {
    // normal code
}
```

| Rule | Detail |
|---|---|
| Early return, reduce nesting | Handle error and return immediately |

```go
// bad
if err != nil {
    // error code
} else {
    // normal code
}

// good
if err != nil {
    // error handling
    return err
}
// normal code
```

| Rule | Detail |
|---|---|
| Separate declaration if result used outside `if` | Keep scope clean |

```go
// bad
if v, err := foo(); err != nil {
    // error handling
}

// good
v, err := foo()
if err != nil {
    // error handling
}
```

| Rule | Detail |
|---|---|
| Check errors independently | Do not combine with other logic checks |

```go
// bad
v, err := foo()
if err != nil || v  == nil {
    // error handling
    return err
}

// good
v, err := foo()
if err != nil {
    // error handling
    return err
}

if v == nil {
    // error handling
    return errors.New("invalid value v")
}
```

| Rule | Detail |
|---|---|
| Use bare return for initialization patterns | |

```go
v, err := f()
if err != nil {
    // error handling
    return // or continue.
}
```

| Rule | Detail |
|---|---|
| Centralize reusable error variables | Group at package level |

```go
var (
    ErrUnrecognizedType            = errors.New("unrecognized type")
    ErrShouldNotSharding           = errors.New("should not sharding")
    ErrInvalidSQLStatement          = errors.New("invalid sql statement")
    ErrUnsupportedSQLSubQuery          = errors.New("unsupported sub-query")
    ErrUnsupportedSQLJoin          = errors.New("unsupported join")
)
```

| Rule | Detail |
|---|---|
| Declare explicit error variables | When the error appears multiple times or needs external capture |
| Error variable naming | Unexported: `err` prefix (e.g., `errSomething`); exported: `Err` prefix (e.g., `ErrSomething`) |
| Error variable placement | Single per file: at file beginning; Multiple in small files: at top; Large files: near relevant code block; Separate error vars from regular vars |

**Error message guidelines:**

| Rule | Detail |
|---|---|
| Lowercase start, no trailing punctuation | `errors.New("redis connection failed")` NOT `"Redis connection failed"` or `"redis connection failed."` |
| No non-ASCII characters | |
| Tell users what they CAN do | Not what they cannot do |
| Use `must` for requirements | `must be greater than 0`, `must match regex '[a-z]+'` |
| Use `must not` for format errors | `must not contain` |
| Use `may not` for actions | `may not be specified when otherField is empty`, `only name may be specified` |
| Single-quote literal values | `must not contain '..'` |
| Backtick other field names | `must be greater than 'request'` |
| Use words, not symbols for inequality | `must be less than 256`, `must be greater than or equal to 0` (NOT `larger than`, `bigger than`, `more than`, `higher than`) |
| Use inclusive ranges for numbers | |
| Go 1.13+ error generation | `fmt.Errorf("module xxx: %w", err)` |

### 1.5 `recover` Usage

- `recover()` only works inside `defer` functions (nesting ineffective), and only within the current goroutine.
- For more context, log the call stack after `recover()`.

```go
// good — recover in a defer, log the stack, re-panic only for unrecoverable states
func handler() {
    defer func() {
        if err := recover(); err != nil {
            // Log the panic with a full stack trace for debugging.
            buf := make([]byte, 64<<10)
            buf = buf[:runtime.Stack(buf, false)]
            log.Printf("panic recovered: %v\n%s", err, buf)
        }
    }()
    // ...
}
```

### 1.6 `panic` Handling

| Rule | Detail |
|---|---|
| Avoid panic except at critical startup | Do not panic on every error; handle errors |

```go
// bad
if err != nil {
    panic("xxx")
}

// good
if err != nil {
    // error handling
}
```

| Rule | Detail |
|---|---|
| In main package | Only panic when program completely cannot run (can't open files, can't connect to DB) |
| In main package | Use `log.Fatal` to log errors before exiting, so errors are in log files |
| Exported interfaces | Must never panic |
| Within packages | Use error return, not panic |

### 1.7 Unit Testing

| Rule | Detail |
|---|---|
| Test file naming | `example_test.go` |
| Coverage | Every important exported function must have tests |
| Exported types/functions in test files | Can omit comments (they are package-external-only) |
| Test function naming | `func TestBar_Foo` for method `func (b *Bar) Foo` |

### 1.8 Type Assertion Failure Handling

Always use the "comma ok" idiom. Single-return type assertion panics on incorrect types.

```go
// bad
t := n.(int)

// good
t, ok := n.(int)
if !ok {
    // error handling
}
```

---

## 2. Naming Conventions (命名规范)

### 2.1 Package Naming

| Rule | Detail |
|---|---|
| Match directory name | Short, meaningful, don't conflict with stdlib |
| Exception | `foo_test` for test packages |
| All lowercase | No uppercase or underscores; use multi-level directories for hierarchy |
| Dashes in project names | For multi-word project names |
| No plurals | e.g., `net/url` NOT `net/urls` |
| No generic names | Avoid `common`, `util`, `shared`, `lib` (exception: onexstack shared packages `pkg/util/*` are fixed by the framework and reused as-is) |
| Simple and clear | e.g., `net`, `time`, `log` |
| Avoid shadowing stdlib | |

```go
// bad
package buf
package util
package strings

// good
package bufio
```

### 2.2 Function Naming

| Rule | Detail |
|---|---|
| Verb or verb phrase | e.g., `postPayment`, `DeletePage`, `SaveOrder` |
| CamelCase | Capitalize per access control: `MixedCaps` or `mixedCaps` |
| Exceptions | Auto-generated code (`xxxx.pb.go`) and underscore-named test grouping (`TestMyFunction_WhatIsBeingTested`) |
| No package context in function name | Package name + function name are always paired; don't duplicate info. Struct/interface methods are exempt |
| Omit return type from name | When function returns type `Foo`, e.g., `time.Now()` and `time.Parse()` both return `time.Time` |

### 2.3 File Naming

| Rule | Detail |
|---|---|
| Short and meaningful | |
| All lowercase | Use underscores if needed |

```go
BaseApiType.go ->  base_api_type.go
fooBar.go -> foo_bar.go
Service.go -> service.go
```

### 2.4 Struct Naming

| Rule | Detail |
|---|---|
| CamelCase | Capitalize per access control |
| Noun or noun phrase | Not a verb: `Node`, `NodeSpec` |
| No meaningless names | Avoid `Data`, `Info` |
| Multi-line declaration and init | |

```go
// User multi-line declaration
type User struct {
    Name  string
    Email string
}

// Multi-line initialization
u := User{
    Name:  "colin",
    Email: "colin404@foxmail.com",
}
```

### 2.5 Interface Naming

| Rule | Detail |
|---|---|
| Single-method interface | Suffix with `-er` (e.g., `Reader`, `Writer`) |
| Two-method interface | Combine names (e.g., `ReadWriter`) |
| Three+ methods | Like struct naming |

```go
// Seeking to an offset before the start of the file is an error.
// Seeking to any positive offset is legal, but the behavior of subsequent
// I/O operations on the underlying object is implementation-dependent.
type Seeker interface {
    Seek(offset int64, whence int) (int64, error)
}

// ReadWriter is the interface that groups the basic Read and Write methods.
type ReadWriter interface {
    Reader
    Writer
}
```

### 2.6 Variable Naming

| Rule | Detail |
|---|---|
| CamelCase | Capitalize per access control |
| Shorten in simple contexts | `user` -> `u`, `userID` -> `uid` |
| Proper noun capitalization | Private + noun first: lowercase (`apiClient`); otherwise: original casing (`APIClient`, `repoID`, `UserID`) |

Common proper nouns (initialisms):

```go
// A GonicMapper that contains a list of common initialisms taken from golang/lint
var LintGonicMapper = GonicMapper{
    "API":   true,
    "ASCII": true,
    "CPU":   true,
    "CSS":   true,
    "DNS":   true,
    "EOF":   true,
    "GUID":  true,
    "HTML":  true,
    "HTTP":  true,
    "HTTPS": true,
    "ID":    true,
    "IP":    true,
    "JSON":  true,
    "LHS":   true,
    "QPS":   true,
    "RAM":   true,
    "RHS":   true,
    "RPC":   true,
    "SLA":   true,
    "SMTP":  true,
    "SSH":   true,
    "TLS":   true,
    "TTL":   true,
    "UI":    true,
    "UID":   true,
    "UUID":  true,
    "URI":   true,
    "URL":   true,
    "UTF8":  true,
    "VM":    true,
    "XML":   true,
    "XSRF":  true,
    "XSS":   true,
}
```

| Rule | Detail |
|---|---|
| Bool variable prefix | `Has`, `Is`, `Can`, or `Allow` |

```go
var hasConflict bool
var isExist bool
var canManage bool
var allowGitHook bool
```

| Rule | Detail |
|---|---|
| Short local variables | `buf` for `buffer`, `i` for `index` |

### 2.7 Constant Naming

| Rule | Detail |
|---|---|
| CamelCase | Capitalize per access control |
| Enum-type constants | Define a custom type first |

```go
// Code defines an error code type.
type Code int

// Internal errors.
const (
    // ErrUnknown - 0: An unknown error occurred.
    ErrUnknown Code = iota
    // ErrFatal - 1: An fatal error occurred.
    ErrFatal
)
```

### 2.8 Error Naming

| Rule | Detail |
|---|---|
| Error type | Written as `FooError` |

```go
type ExitError struct {
    // ....
}
```

| Rule | Detail |
|---|---|
| Error variable | Written as `ErrFoo` |

```go
var ErrFormat = errors.New("unknown format")
```

### 2.9 Other Naming Rules

| Rule | Detail |
|---|---|
| Method receiver naming | Avoid `me`, `self`, `this`; use 1-2 letter abbreviations (e.g., `c` for `Client`, `p` for `Person`); keep consistent within same type |

```go
// bad
func (this *ConditionChain) Or(c Condition) {
 this.OrItems = append(this.OrItems, c)
}
func (self *Person) Say(s string ) {
 self.Content = append(self.Content, s)
}

// good
func (c *ConditionChain) Or(cond Condition) {
 c.OrItems = append(c.OrItems, cond)
}
func (p *Person) Say(s string ) {
 p.Content = append(p.Content, s)
}
```

| Rule | Detail |
|---|---|
| Standard abbreviations | Use consistent, industry-standard abbreviations |

```text
temp => tmp
flag => flg
statistic => stat
increment => inc
message => msg
buffer => buf
error => err
argument => arg
parameters => params
initialize => init
index => idx
context => ctx
clear => clr
pointer => ptr
previous => prev
request => req
response => resp|rsp
maximum => max
minimum => min
result => ret/res
```

| Rule | Detail |
|---|---|
| Reflect design patterns in names | Helps readers understand architecture quickly |

```go
type OrderFactory interface {
}
type LoginProxy interface {
}
```

---

## 3. Comment Conventions (注释规范)

**Principle**: Comments should accurately reflect design intent and code logic, describe business meaning, and help others quickly understand code context. Use consistent language (Chinese or English) within a module; avoid mixed languages and "Chinglish".

| Rule | Detail |
|---|---|
| Comment every exported name | Brief introduction for exported variables, functions, structs, interfaces |
| Use `//` line comments | NOT `/* */` block comments. Exception: package-level copyright headers or large block comments |
| Max 120 chars per comment line | Break longer comments across lines gracefully |
| Complete sentence format | `// Name description.` -- starts with the commented name, ends with period |

```go
// bad
// logs the flags in the flagset.
func PrintFlags(flags *pflag.FlagSet) {
    // normal code
}

// good
// PrintFlags logs the flags in the flagset.
func PrintFlags(flags *pflag.FlagSet) {
    // normal code
}
```

| Rule | Detail |
|---|---|
| Remove commented-out code before review | Or explain why it remains and next steps |
| Separate multi-paragraph comments with blank lines | |

```go
// Package superman implements methods for saving the world.
//
// Experience has shown that a small number of procedures can prove
// helpful when attempting to save the world.
package superman
```

### 3.1 Package Comments

| Rule | Detail |
|---|---|
| Exactly one package-level comment per package | Format: `// Package <name> <description>` |

```go
// Package genericclioptions contains flags which can be added to you command, bound, completed, and produce
// useful helper functions.
package genericclioptions
```

### 3.2 Variable/Constant Comments

| Rule | Detail |
|---|---|
| Comment every exported var/const | Format: `// VarName description` |

```go
// ErrSigningMethod defines invalid signing method error.
var ErrSigningMethod = errors.New("Invalid signing method")
```

| Rule | Detail |
|---|---|
| Large const/var blocks | Add a summary comment before the block, then per-line or end-of-line comments |

```go
// Code must start with 1xxxxx.
const (
    // ErrSuccess - 200: OK.
    ErrSuccess int = iota + 100001

    // ErrUnknown - 500: Internal server error.
    ErrUnknown

    // ErrBind - 400: Error occurred while binding the request body to the struct.
    ErrBind

    // ErrValidation - 400: Validation failed.
    ErrValidation
)
```

### 3.3 Struct Comments

| Rule | Detail |
|---|---|
| Comment every exported struct/interface | Format: `// StructName description.` |
| Comment unclear exported fields | Place before the field or at end of line |

```go
// User represents a user restful resource. It is also used as gorm model.
type User struct {
    // Standard object's metadata.
    metav1.ObjectMeta `json:"metadata,omitempty"`

    Nickname string `json:"nickname" gorm:"column:nickname"`
    Password string `json:"password" gorm:"column:password"`
    Email    string `json:"email" gorm:"column:email"`
    Phone    string `json:"phone" gorm:"column:phone"`
    IsAdmin  int    `json:"isAdmin,omitempty" gorm:"column:isAdmin"`
}
```

### 3.4 Method Comments

| Rule | Detail |
|---|---|
| Comment every exported function/method | Format: `// FunctionName description.` |

```go
// BeforeUpdate run before update database record.
func (p *Policy) BeforeUpdate() (err error) {
    // normal code
    return nil
}
```

### 3.5 Type Comments

| Rule | Detail |
|---|---|
| Comment every exported type definition and alias | Format: `// TypeName description.` |

```go
// Code defines an error code type.
type Code int
```

---

## 4. Types (类型)

### 4.1 Strings

**Empty string check:**

```go
// bad
if s == "" {
    // normal code
}

// good
if len(s) == 0 {
    // normal code
}
```

**[]byte/string equality comparison:**

```go
// good — bytes.Equal returns bool, use directly for equality
var s1 []byte
var s2 []byte
...
if bytes.Equal(s1, s2) {
    // equal
}
if !bytes.Equal(s1, s2) {
    // not equal
}

// good — bytes.Compare is for ordering (sort), not equality
switch bytes.Compare(s1, s2) {
case -1: // s1 < s2
case 0:  // s1 == s2
case 1:  // s1 > s2
}
```

**Complex strings use raw strings to avoid escaping:**

```go
// bad
regexp.MustCompile("\\.")

// good
regexp.MustCompile(`\.`)
```

### 4.2 Slices

**Empty slice check:**

```go
// bad — assignment (=) is invalid; also a redundant nil check
if len(slice) = 0 {
    // normal code
}

// good — len() == 0 covers both nil and empty slices
if len(slice) == 0 {
    // normal code
}
```
(Also applies to map and channel.)

**Slice declaration:**

```go
// bad
s := []string{}
s := make([]string, 0)

// good
var s []string
```

**Slice copy:**

```go
// bad
var b1, b2 []byte
for i, v := range b1 {
   b2[i] = v
}
for i := range b1 {
   b2[i] = b1[i]
}

// good
copy(b2, b1)
```

**Slice append:**

```go
// bad
var a, b []int
for _, v := range a {
    b = append(b, v)
}

// good
var a, b []int
b = append(b, a...)
```

### 4.3 Structs

**Struct initialization (multi-line format):**

```go
type user struct {
    Id   int64
    Name string
}

u1 := user{100, "Colin"}

u2 := user{
    Id:   200,
    Name: "Lex",
}
```

---

## 5. Control Structures (控制结构)

### 5.1 `if`

**Use initialization statement for local variables:**

```go
if err := loadConfig(); err != nil {
    // error handling
    return err
}
```

**Direct bool judgment (no comparison):**

```go
var isAllow bool
if isAllow {
    // normal code
}
```

### 5.2 `for`

**Short declaration for local variables:**

```go
sum := 0
for i := 0; i < 10; i++ {
    sum += 1
}
```

**No `defer` inside `for` loop:** `defer` only executes on function exit, not loop iteration exit. Wrap in a closure if needed.

```go
// bad
for file := range files {
    fd, err := os.Open(file)
    if err != nil {
    return err
    }
    defer fd.Close()
    // normal code
}

// good
for file := range files {
    func() {
    fd, err := os.Open(file)
    if err != nil {
        return err
    }
    defer fd.Close()
    // normal code
    }()
}
```

### 5.3 `range`

**Discard second item if only key is needed:**

```go
for key := range keys {
// normal code
}
```

**Discard first item if only value is needed:**

```go
sum := 0
for _, value := range array {
    sum += value
}
```

### 5.4 `switch`

**Must have `default` case:**

```go
switch os := runtime.GOOS; os {
    case "linux":
    fmt.Println("Linux.")
    case "darwin":
    fmt.Println("OS X.")
    default:
    fmt.Printf("%s.\n", os)
}
```

### 5.5 `goto`

| Rule | Detail |
|---|---|
| Business code: forbidden | |
| Framework/low-level code: avoid if possible | |

---

## 6. Functions and Methods (函数与方法)

**Principles**:
- Name functions by WHAT they do, not HOW they do it
- Single responsibility: a function should do one thing and do it well

| Rule | Detail |
|---|---|
| Parameters/return values | Start with lowercase |
| Max 5 input params, max 3 return values | Too many params/returns hurts readability |
| Function grouping and ordering | Group by rough call order; group by receiver within same file |
| Prefer value passing | Over pointer passing |
| No pointers for map, slice, chan, interface | They are already reference types |
| Max 80 lines per function body | Excluding comments and signature; extract core logic |
| Pass pointer for large structs | Avoid deep copy |
| No bare/naked returns | Use explicit return variable names for readability |

```go
// bad
func run() (n int, err error) {
    // ...
    return
}

// good
func run() (n int, err error) {
    // ...
    return n, err
}
```

### 6.1 Function Parameters

| Rule | Detail |
|---|---|
| Named returns for 2-3 same-type results | Or when meaning is unclear from context |

```go
func coordinate() (x, y float64, err error) {
    // normal code
}
```

> Note: Prefer defining variables inside the function and returning them explicitly. But meaningful named returns are clearer when multiple same-type results exist.

| Rule | Detail |
|---|---|
| Lowercase for params and returns | |
| Prefer value passing | Not pointer |
| Max 5 params | |
| Max 3 return values | Use struct for more |

### 6.2 `defer`

| Rule | Detail |
|---|---|
| `defer` immediately after resource creation | Go 1.14+ has negligible defer overhead, even in performance-sensitive code |
| Check error before `defer` | |

```go
rep, err := http.Get(url)
if err != nil {
    return err
}

defer resp.Body.Close()
```

### 6.3 Method Receivers

| Rule | Detail |
|---|---|
| Use first letter lowercase of type name | |
| Don't use single char for functions > 20 lines | |
| No `me`, `this`, `self` | |
| Pointer vs value | Use pointer if receiver data changes |

```go
func(w Win) Foo(p Param) int     // w won't change
func(w *Win) Foo(p Param) int    // w may change data
```

### 6.4 Nesting

| Rule | Detail |
|---|---|
| Max nesting depth: 4 levels | |

### 6.5 Variable Naming

| Rule | Detail |
|---|---|
| Declare near first use | Proximity principle |
| No magic numbers appearing twice+ | Replace with named constant |

```go
// PI ...
const Price = 3.14

func getAppleCost(n float64) float64 {
    return Price * n
}

func getOrangeCost(n float64) float64 {
    return Price * n
}
```

---

## 7. Dependency Management (依赖管理)

| Rule | Detail |
|---|---|
| Use Go Modules | Required for Go 1.11+ |
| Do NOT commit `vendor/` directory | When using Go Modules |
| MUST commit `go.sum` | When using Go Modules |

---

## 8. Maintainability and Extensibility (代码可维护及可扩展性约束)

| Rule | Detail |
|---|---|
| Avoid `init()` when possible | Max one per file, one per package. Explicit initialization is clearer |
| No error-prone operations in `init()` | e.g., initializing resource connections. Provide explicit `Init()` functions |
| `iota` for internal constants only | Not for business logic constants |
| Enum types: custom type + `iota` | Declare in const block with custom type; each const group resets iota |

```go
// good
type SameSite int
const (
    SameSiteDefaultMode SameSite = iota + 1
    SameSiteLaxMode
    SameSiteStrictMode
)
```

---

## 9. Package Design and Management (包设计与管理)

**File organization order:**

```text
Package declaration
Imports
Constants
Global variables
Type definitions
Methods/Functions (package-level first, then type methods; public first, then private)
```

**Import grouping (blank-line separated):**

```go
// Example
import (
    "context"
    "fmt"

    "github.com/distribution/reference"
    apierrors "k8s.io/apimachinery/pkg/api/errors"
    "k8s.io/apimachinery/pkg/runtime"
    "k8s.io/apimachinery/pkg/util/validation/field"
    ctrl "sigs.k8s.io/controller-runtime"
    "sigs.k8s.io/controller-runtime/pkg/webhook"
    "sigs.k8s.io/controller-runtime/pkg/webhook/admission"

    known "github.com/superproj/onex/internal/pkg/known/controllermanager"
    "github.com/superproj/onex/pkg/apis/apps/v1beta1"
)
```

---

## 10. Testing (测试)

| Rule | Detail |
|---|---|
| Test file naming | `<file>_test.go` |
| Test function naming | Method: `Test<Type>_<Method>` (e.g., `TestUserService_CreateUser`); free function: `Test<Function>_<Condition>` (e.g., `TestGenerate_ReturnsValidToken`) |
| File location | Same directory as code under test, or unified `tests/` package |
| Use `testify` for assertions | Recommended |

```go
// bad
func TestAdd(t *testing.T) {
    actual := 2 + 2
    expected := 4
    if (actual != expected) {
        t.Errorf("Expected %d, but got %d", expected, actual)
    }
}

// good
import "github.com/stretchr/testify/assert"
func TestAdd(t *testing.T) {
    actual := 2 + 2
    expected := 4
    assert.Equal(t, expected, actual)
}
```

| Rule | Detail |
|---|---|
| Fine-grained tests | Helps pinpoint problems |
| Repeatable tests | Independent of external environment |

**BCE Testing Principle:**

| Letter | Meaning | Description |
|---|---|---|
| **B** | Border | Boundary value tests (loop boundaries, special values, special time points) |
| **C** | Correct | Correct input producing expected output |
| **E** | Error | Force incorrect inputs (illegal params, disallowed input) and verify expected error behavior |

---

## 11. Best Practices (最佳实践)

| Rule | Detail |
|---|---|
| Minimize global variables | Pass via parameters; keeps functions stateless, reducing coupling and aiding testing |
| Compile-time interface compliance check | |

```go
type LogHandler struct {
  h   http.Handler
  log *zap.Logger
}
var _ http.Handler = LogHandler{}
```

| Rule | Detail |
|---|---|
| Create context per request | Save request info (e.g., requestID) and propagate through call chain |

### 12.1 Performance

| Rule | Detail |
|---|---|
| Prefer `[]byte` over `string` for mutations | Strings are immutable; modifications require new allocation |
| Prefer `strconv` over `fmt` | For conversions |
| Use `bytes.Buffer.WriteString` for loop string concatenation | Avoids repeated allocations |

### 12.2 Important Notes

| Rule | Detail |
|---|---|
| `append` may reallocate | Returned address may differ from original |
| Map value modification requires pointer | Otherwise overwrite the entire value |
| Map requires mutex for concurrent access | Not goroutine-safe |
| `interface{}` conversion panics at runtime | Compiler can't check; handle carefully |
| High-concurrency: avoid `==` for exit/stop conditions | Use range checks (`>`, `<`). e.g., inventory can go negative under race conditions |
| `context.Context` must be first parameter | Never store in a struct |

---

## References

- [CodeReviewComments](https://github.com/golang/go/wiki/CodeReviewComments#package-names)
- [Effective Go](https://golang.org/doc/effective_go.html)
- [Google Style Guides](https://google.github.io/styleguide/)
- [Kubernetes Code Conventions](https://github.com/kubernetes/community/blob/master/contributors/guide/coding-conventions.md)
- [Godoc: documenting Go code](https://go.dev/blog/godoc)
- [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)
