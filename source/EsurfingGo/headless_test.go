package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestHeadlessBootAndSlowProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{delay: 3 * time.Second}
		l.onOpen = func(_ context.Context, n int) error {
			if n == 1 {
				return errLink
			}
			return nil
		}
		l.onProbe = func(ctx context.Context, _ int) observation {
			<-ctx.Done()
			return observation{}
		}
		r := run(t, newMemory(), l, true)
		// No GUI command or network notification during startup.
		advanceClock(2 * time.Second)
		advanceClock(3 * time.Second)
		if l.submits != 1 || l.probes != 1 || len(l.beat) != 1 {
			t.Fatal("blocked heartbeat", l.submits, l.probes, len(l.beat))
		}
		r.close()
		if l.closed != 1 || l.ended != 1 {
			t.Fatal("shutdown did not join both workers", l.closed, l.ended)
		}
	})
}

func TestServiceStartsWithoutGUI(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{}
		r := run(t, newMemory(), l, false)
		advanceClock(24 * time.Hour)
		if l.submits != 1 || len(l.beat) == 0 || r.state().State != "online" {
			t.Fatal("service depended on GUI or repeated login", l.submits, len(l.beat))
		}
	})
}

func TestUnattendedPortalCycles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{}
		handoffs := 0
		l.onOpen = func(_ context.Context, n int) error {
			if n > 1 && l.previous.usable(l.Device()) {
				handoffs++
			}
			return nil
		}
		l.onProbe = func(_ context.Context, n int) observation {
			if n <= 300 && n%3 != 1 {
				return l.captive()
			}
			return observation{online: true}
		}
		r := run(t, newMemory(), l, true)
		advanceClock(time.Hour)
		if l.submits != 101 || len(l.fresh) != 101 || l.closed != 100 || l.ended != 0 {
			t.Fatal("unexpected login or cleanup count", l.submits, len(l.fresh), l.closed, l.ended)
		}
		if handoffs != 100 || r.state().State != "online" {
			t.Fatal("lost portal handoff or failed to recover")
		}
		r.close()
		if l.closed != 101 || l.ended != 1 {
			t.Fatal("shutdown did not release final session exactly once")
		}
	})
}

func TestExternalAddressNoise(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{external: true}
		e, err := newEngine(newMemory(), l.open, true)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		wake := make(chan uint32)
		done := make(chan struct{})
		go func() { defer close(done); e.loop(ctx, wake) }()
		defer func() { cancel(); <-done }()
		synctest.Wait()
		for i := 0; i < 100; i++ {
			wake <- 321
			synctest.Wait()
		}
		if l.probes != 0 {
			t.Fatal("unrelated interface caused probes", l.probes)
		}
		// Synchronize the read above with the actor before its next timer fires.
		(&runner{e: e}).state()
		advanceClock(10 * time.Second)
		wake <- uint32(l.Device().Index)
		synctest.Wait()
		wake <- 0
		synctest.Wait()
		if l.probes != 3 || l.submits != 0 || len(l.fresh) != 1 {
			t.Fatal("timer, selected adapter or resume lost", l.probes, l.submits, len(l.fresh))
		}
	})
}
