// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package engine

import (
	"math"
	"math/rand"
	"time"
)

const (
	// defaultBackoffBase is the first wait after a process fails.
	defaultBackoffBase = time.Second
	// defaultBackoffCap bounds it. A minute is long enough that a service
	// needing longer is better restarted by hand, and short enough that one
	// that recovers is back inside a coffee break.
	defaultBackoffCap = time.Minute
)

// Backoff is how long a restarter waits between attempts. The zero value is
// usable: it doubles from a second to a minute.
type Backoff struct {
	Base   time.Duration
	Factor float64
	Cap    time.Duration
	// Rand supplies a fraction in [0,1) for the jitter. It is a field so that a
	// test can make the sequence reproducible; nil means the global generator.
	Rand func() float64
}

// Next returns how long to wait before attempt number attempt, counting from
// zero.
//
// # Equal jitter, and why
//
// The wait is half the interval plus a random half. Full jitter — the whole
// interval random from zero — is the textbook choice for spreading load across
// a fleet, and it is the wrong one here: it hands out waits arbitrarily close
// to zero, so a service that crashes on startup spins at full speed while
// looking like it has a backoff. Half the interval is a floor that still
// spreads the restarts out.
func (b Backoff) Next(attempt int) time.Duration {
	base := b.Base
	if base <= 0 {
		base = defaultBackoffBase
	}
	limit := b.Cap
	if limit <= 0 {
		limit = defaultBackoffCap
	}
	factor := b.Factor
	if factor < 1 {
		factor = 1
	}
	if attempt < 0 {
		attempt = 0
	}

	raw := float64(base) * math.Pow(factor, float64(attempt))
	if raw > float64(limit) || math.IsInf(raw, 0) {
		raw = float64(limit)
	}
	if raw < float64(base) {
		raw = float64(base)
	}

	half := raw / 2
	return time.Duration(half + b.rand()*half)
}

func (b Backoff) rand() float64 {
	if b.Rand != nil {
		return b.Rand()
	}
	return rand.Float64()
}

// BackoffFor is the backoff a process asked for, defaulted.
func BackoffFor(base, factor, capSeconds float64) Backoff {
	b := Backoff{}
	if base > 0 {
		b.Base = time.Duration(base * float64(time.Second))
	}
	if factor > 0 {
		b.Factor = factor
	}
	if capSeconds > 0 {
		b.Cap = time.Duration(capSeconds * float64(time.Second))
	}
	return b
}
