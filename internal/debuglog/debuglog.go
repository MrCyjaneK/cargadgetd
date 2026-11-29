// Package debuglog samples repeating debug lines.
// The first 500 of a stream are logged. The 500th says later packets are
// ignored. After that the stream logs every 1,000th packet through 10,000,
// every 10,000th through 100,000, then every 100,000th.
package debuglog

import (
	"sync"
	"time"
)

// HeadN is how many payload bytes a full debug line includes.
const HeadN = 1024

// FailHeadN is the shorter head used when encrypt or decrypt fails.
const FailHeadN = 64

// Head returns the first n bytes of b, or b when it is shorter.
func Head(b []byte, n int) []byte {
	if n > len(b) {
		n = len(b)
	}
	if n < 0 {
		n = 0
	}
	return b[:n]
}

// Allow reports whether packet n of a stream (1-based) is logged.
func Allow(n uint64) bool {
	switch {
	case n <= 500:
		return true
	case n <= 10_000:
		return n%1_000 == 0
	case n <= 100_000:
		return n%10_000 == 0
	default:
		return n%100_000 == 0
	}
}

// Hit is one sampling decision.
type Hit struct {
	Emit bool
	// Announce is set on packet 500, the last fully logged packet.
	Announce bool
	// Sampled is set on logged packets after the 500th.
	Sampled bool
	// Skipped is how many packets of this stream were not logged since the
	// previous logged packet.
	Skipped uint64
	// Elapsed is the time from the previous logged packet to this one.
	Elapsed time.Duration
}

// Table counts independent streams. The zero value is ready to use.
type Table struct {
	mu sync.Mutex
	m  map[string]*stream
}

type stream struct {
	n     uint64
	lastN uint64
	last  time.Time
}

// Next advances key by one packet and reports whether this one is logged.
func (t *Table) Next(key string, now time.Time) Hit {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = make(map[string]*stream)
	}
	s := t.m[key]
	if s == nil {
		s = &stream{}
		t.m[key] = s
	}
	s.n++
	n := s.n
	if !Allow(n) {
		return Hit{}
	}
	hit := Hit{Emit: true, Announce: n == 500, Sampled: n > 500}
	if s.lastN > 0 {
		hit.Skipped = n - s.lastN - 1
		if !s.last.IsZero() {
			hit.Elapsed = now.Sub(s.last)
		}
	}
	s.lastN = n
	s.last = now
	return hit
}
