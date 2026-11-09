// Package log provides a minimal logging interface for the semver package,
// backed by log/slog. It replaces the deprecated github.com/apex/log dependency.
package log

import "log/slog"

// Fields is a key-value map for structured log fields.
type Fields map[string]any

// entry holds pending structured fields before the log call.
type entry struct {
	attrs []any
}

// Debug logs a debug message.
func Debug(message string) {
	slog.Debug(message)
}

// Info logs an info message.
func Info(message string) {
	slog.Info(message)
}

// Warn logs a warning message.
func Warn(message string) {
	slog.Warn(message)
}

// Error logs an error message.
func Error(message string) {
	slog.Error(message)
}

// WithField returns an entry that will include the given key-value pair
// when the log method is called.
func WithField(key string, value any) *entry {
	return &entry{attrs: []any{key, value}}
}

// WithFields returns an entry that will include the given key-value pairs
// when the log method is called.
func WithFields(fields Fields) *entry {
	attrs := make([]any, 0, len(fields)*2)
	for k, v := range fields {
		attrs = append(attrs, k, v)
	}
	return &entry{attrs: attrs}
}

// Debug logs a debug message with structured fields.
func (e *entry) Debug(message string) {
	slog.Debug(message, e.attrs...)
}

// Info logs an info message with structured fields.
func (e *entry) Info(message string) {
	slog.Info(message, e.attrs...)
}

// Warn logs a warning message with structured fields.
func (e *entry) Warn(message string) {
	slog.Warn(message, e.attrs...)
}

// Error logs an error message with structured fields.
func (e *entry) Error(message string) {
	slog.Error(message, e.attrs...)
}

// WithError attaches an error to the log entry.
func WithError(err error) *entry {
	return &entry{attrs: []any{"error", err}}
}

// SetDebug enables debug-level logging.
func SetDebug(enable bool) {
	if enable {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}
}

// SetDiscard suppresses all log output.
func SetDiscard() {
	slog.SetLogLoggerLevel(slog.LevelError + 1)
}
