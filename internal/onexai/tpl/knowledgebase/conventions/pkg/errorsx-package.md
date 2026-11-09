---
use: errorsx
title: ErrorX Package Design
short: 'Get the ErrorX error package design: struct definition, API, error wrapping, and integration patterns'
group: API & Error Handling
---



The specification documents have been processed into AI-friendly content

# errorsx Error Package

This document describes a standard error package design: [errorsx](https://github.com/onexstack/onexstack/tree/master/pkg/errorsx). For usage examples, see the [miniblog](https://github.com/onexstack/miniblog) project.

`errorsx` means "extended error handling package."

The error return conventions followed by errorsx are documented in: [Error Return Convention](https://larkfive.sg.larksuite.com/wiki/UVyawrT4TiUFbTk8A5blJ0Lyg2b).

## Package Design

When developing a custom error package, give it a readable, understandable name. In Go, if a custom package is named `errors`, `context`, or similar, it will conflict with the standard library package of the same name. When both must be used in the same file, the standard library package is typically aliased, e.g., `import stderrors "errors"`.

To avoid frequent aliasing, name custom packages to avoid conflicts. The convention is to name potentially conflicting packages as `<original name>x`, where the "x" stands for extended (or experimental). This is a community extension naming convention, not an official Go specification. It signals that the package extends or supplements the standard library package's functionality.

### ErrorX Struct

Because the error package is named `errorsx`, a struct named `ErrorX` is defined for consistency to describe error details:

```go
// ErrorX defines the error type used in the OneX project system, describing error details.
type ErrorX struct {
    // Code represents the HTTP status code for client-facing error identification.
    Code int `json:"code,omitempty"`

    // Reason represents the error cause, typically a business error code for precise troubleshooting.
    Reason string `json:"reason,omitempty"`

    // Message represents a brief error message, usually safe to expose to users.
    Message string `json:"message,omitempty"`

    // Metadata stores extra contextual information related to the error, useful for debugging.
    Metadata map[string]string `json:"metadata,omitempty"`
}
```

`ErrorX` is an error type, so it must implement the `Error` method:

```go
// Error implements the error interface's `Error` method.
func (err *ErrorX) Error() string {
    return fmt.Sprintf("error: code = %d reason = %s message = %s metadata = %v",
        err.Code, err.Reason, err.Message, err.Metadata)
}
```

The `Error()` return includes the HTTP status code, error reason, error message, and extra metadata. These comprehensive details help developers quickly locate issues.

### Builder Methods (Chained Calls)

In Go projects, there are many causes for errors, and developers usually want to return meaningful error messages to users. Thus, methods are needed to set the `Message` and `Metadata` fields on `ErrorX`.

`ErrorX` provides `WithMessage`, `WithMetadata`, and `KV` methods:

```go
// WithMessage sets the error's Message field.
func (err *ErrorX) WithMessage(format string, args ...any) *ErrorX {
    err.Message = fmt.Sprintf(format, args...)
    return err
}

// WithMetadata sets the metadata.
func (err *ErrorX) WithMetadata(md map[string]string) *ErrorX {
    err.Metadata = md
    return err
}

// KV appends key-value pairs to metadata.
func (err *ErrorX) KV(kvs ...string) *ErrorX {
    if err.Metadata == nil {
        err.Metadata = make(map[string]string)
    }

    for i := 0; i < len(kvs); i += 2 {
        // kvs must be in pairs
        if i+1 < len(kvs) {
            err.Metadata[kvs[i]] = kvs[i+1]
        }
    }
    return err
}
```

The `WithXXX` naming convention is common in Go and means "set XXX." The `KV` method appends key-value pairs to `Metadata`. All three methods return `*ErrorX` to enable chained method calls:

```go
err := new(ErrorX)
err.WithMessage("Message").WithMetadata(map[string]string{"key":"value"})
```

Chained method calls are a common Go design pattern that simplifies code, improves readability, reduces error potential, and enhances extensibility.

### gRPC Integration

The `errorsx` package is designed for both HTTP and gRPC interfaces. `ErrorX` implements the `GRPCStatus()` method to convert the custom error type into gRPC's `status.Status` type:

```go
// GRPCStatus returns a gRPC status representation.
func (err *ErrorX) GRPCStatus() *status.Status {
    details := errdetails.ErrorInfo{Reason: err.Reason, Metadata: err.Metadata}
    s, _ := status.New(httpstatus.ToGRPCCode(err.Code), err.Message).WithDetails(&details)
    return s
}
```

### Error Parsing and Comparison

In Go projects, a generic `error` often needs to be parsed into `*ErrorX` to extract the `Code` and `Reason` fields. `Code` is used to set HTTP status codes; `Reason` is used to identify error types.

The `errorsx` package provides `FromError`, `Code`, and `Reason` functions:

```go
// Code returns the HTTP code of an error.
func Code(err error) int {
    if err == nil {
        return http.StatusOK
    }
    return FromError(err).Code
}

// Reason returns the reason of a specific error.
func Reason(err error) string {
    if err == nil {
        return ErrInternal.Reason
    }
    return FromError(err).Reason
}

// FromError attempts to convert a generic error to the custom *ErrorX type.
func FromError(err error) *ErrorX {
    // If the input error is nil, return nil directly.
    if err == nil {
        return nil
    }

    // Check if the error is already an *ErrorX instance via errors.As.
    if errx := new(ErrorX); errors.As(err, &errx) {
        return errx
    }

    // Try to convert from gRPC status error.
    gs, ok := status.FromError(err)
    if !ok {
        return New(ErrInternal.Code, ErrInternal.Reason, err.Error())
    }

    // Build ErrorX from gRPC status fields.
    ret := New(httpstatus.FromGRPCCode(gs.Code()), ErrInternal.Reason, gs.Message())

    // Extract details from gRPC error details.
    for _, detail := range gs.Details() {
        if typed, ok := detail.(*errdetails.ErrorInfo); ok {
            ret.Reason = typed.Reason
            return ret.WithMetadata(typed.Metadata)
        }
    }

    return ret
}
```

To compare an error against a predefined error, `*ErrorX` implements the `Is` method:

```go
// Is determines whether the current error matches the target error.
// It recursively traverses the error chain and compares the Code and Reason fields.
// Returns true if both Code and Reason are equal; otherwise false.
func (err *ErrorX) Is(target error) bool {
    if errx := new(ErrorX); errors.As(target, &errx) {
        return errx.Code == err.Code && errx.Reason == err.Reason
    }
    return false
}
```

The `Is` method compares only `Code` and `Reason` fields — it does not compare `Message`, because `Message` is typically dynamic and not part of the error type identity.

## Error Code Definitions

After implementing the errorsx package, predefined errors can be declared for convenient reference throughout the codebase. Using predefined errors improves development efficiency and keeps error returns consistent across the project.

The example miniblog project defines its predefined errors in the [internal/pkg/errno](https://github.com/onexstack/miniblog/tree/feature/s08/internal/pkg/errno) directory. Basic error definitions:

```go
var (
    // OK represents a successful request.
    OK = &errorsx.ErrorX{Code: http.StatusOK, Message: ""}

    // ErrInternal represents all unknown server-side errors.
    ErrInternal = errorsx.ErrInternal

    // ...

    // ErrPageNotFound represents a page-not-found error.
    ErrPageNotFound = &errorsx.ErrorX{
        Code:    http.StatusNotFound,
        Reason:  "NotFound.PageNotFound",
        Message: "Page not found.",
    }
    // ...
)
```

See the full file in `internal/pkg/errno` for the complete set. Predefined errors are kept in `internal/pkg` because they are coupled to the miniblog project, not generic error definitions.

## Usage Example

```go
package main

import (
    "fmt"

    "github.com/onexstack/onexstack/pkg/errorsx"
    "github.com/onexstack/miniblog/internal/pkg/errno"
)

func main() {
    // Create an ErrorX representing a database connection failure.
    // Code: 500, Reason: "InternalError.DBConnection", Message: descriptive text.
    errx := errorsx.New(500, "InternalError.DBConnection",
        "Something went wrong: %s", "DB connection failed")

    // Print calls errx.Error(), output:
    // error: code = 500 reason = InternalError.DBConnection message = Something went wrong: DB connection failed metadata = map[]
    fmt.Println(errx)

    // Add metadata for richer error context.
    errx.WithMetadata(map[string]string{
        "user_id":    "12345",
        "request_id": "abc-def",
    })

    // Append more metadata using the concise KV method.
    errx.KV("trace_id", "xyz-789")

    // Update the Message field.
    errx.WithMessage("Updated message: %s", "retry failed")

    // Print again:
    // error: code = 500 reason = InternalError.DBConnection message = Updated message: retry failed metadata = map[request_id:abc-def trace_id:xyz-789 user_id:12345]
    fmt.Println(errx)

    // Call doSomething, which returns an error with a dynamic Message on a predefined error type.
    someerr := doSomething()
    // Prints:
    // error: code = 400 reason = InvalidArgument.UsernameInvalid message = Username is too short metadata = map[]
    fmt.Println(someerr)

    // Is compares only Code and Reason — Message is ignored.
    fmt.Println(errno.ErrUsernameInvalid.Is(someerr))   // true
    fmt.Println(errno.ErrPasswordInvalid.Is(someerr))   // false
}

// doSomething returns a predefined error with a dynamic message.
func doSomething() error {
    // Same Code and Reason as errno.ErrUsernameInvalid, but with a custom Message.
    // This allows Is() to match while the Message varies.
    return errno.ErrUsernameInvalid.WithMessage("Username is too short")
}
```
