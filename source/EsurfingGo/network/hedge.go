package network

import (
	"context"
	"time"
)

// Run the primary immediately. Start the rest when the primary is slow or
// inconclusive. Results are consumed by one owner; deciding early cancels
// no callers that might be using the same parent.
func Hedge[T any](ctx context.Context, grace time.Duration, n int, run func(int) T, consume func(int, T) bool) {
	if n == 0 || ctx.Err() != nil {
		return
	}
	type result struct {
		index int
		value T
	}
	out := make(chan result, n)
	start := func(i int) { go func() { out <- result{i, run(i)} }() }
	start(0)
	var kick <-chan time.Time
	next := 1
	if grace > 0 && n > 1 {
		kick = time.After(grace)
	}
	for remaining := n; remaining > 0; {
		if kick == nil {
			for ; next < n; next++ {
				start(next)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-kick:
		case r := <-out:
			remaining--
			if consume(r.index, r.value) {
				return
			}
		}
		kick = nil
	}
}
