package main

import (
	"testing"
	"testing/synctest"
	"time"
)

// Reading a snapshot must neither restart discovery nor starve work when a
// heartbeat or an exit check is due as the GUI repeatedly asks for status.
func TestReadOnlyTrafficDoesNotStarveDeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{delay: 3 * time.Second}
		r := run(t, newMemory(), l, true)
		for i := 0; i < 1200; i++ {
			if s := r.state(); s.State != "online" {
				t.Fatalf("unexpected state %s", s.State)
			}
			time.Sleep(20 * time.Millisecond)
		}
		synctest.Wait()
		if len(l.beat) != 8 || l.probes != 3 || l.submits != 1 || len(l.fresh) != 1 {
			t.Fatalf("24s of status reads: beats=%d checks=%d submits=%d opens=%d", len(l.beat), l.probes, l.submits, len(l.fresh))
		}
	})
}
