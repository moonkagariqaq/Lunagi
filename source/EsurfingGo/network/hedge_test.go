package network

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestHedgeWork(t *testing.T) {
	for _, tc := range []struct {
		name     string
		primary  time.Duration
		decisive int
		want, ms int
	}{
		{"healthy", 20 * time.Millisecond, 0, 1, 20},
		{"first_inconclusive", 20 * time.Millisecond, 1, 2, 20},
		{"first_stalls", 300 * time.Millisecond, 1, 2, 150},
		{"no_decisive_result", 20 * time.Millisecond, -1, 2, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var calls atomic.Int32
				at := time.Now()
				Hedge(ctx, 150*time.Millisecond, 2, func(i int) bool {
					calls.Add(1)
					if i == 0 {
						select {
						case <-ctx.Done():
							return false
						case <-time.After(tc.primary):
						}
					}
					return i == tc.decisive
				}, func(_ int, yes bool) bool { return yes })
				if n, ms := int(calls.Load()), int(time.Since(at).Milliseconds()); n != tc.want || ms != tc.ms {
					t.Fatal(n, ms)
				} else {
					t.Logf("requests=%d virtual_ms=%d", n, ms)
				}
			})
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	Hedge(ctx, time.Second, 2, func(int) bool { t.Error("started cancelled work"); return false }, func(int, bool) bool { return false })
}
