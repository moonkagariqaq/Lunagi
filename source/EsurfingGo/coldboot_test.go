package main

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestColdBootDNS(t *testing.T) {
	for _, external := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			at := time.Now()
			var tries []time.Duration

			l := &simulated{external: external}
			l.onOpen = func(_ context.Context, n int) error {
				tries = append(tries, time.Since(at))
				if n <= 7 {
					return &discoveryDNSError{l.Device()}
				}
				return nil
			}
			r := run(t, newMemory(), l, true)
			for _, d := range []time.Duration{2, 5, 5, 5, 5, 5} {
				advanceClock(d * time.Second)
			}
			if r.state().State != "waiting" || len(tries) != 7 {
				t.Fatal("DNS alone admitted or stale backoff", tries)
			}
			r.state()
			advanceClock(5 * time.Second)
			st := r.state()
			if external && (st.State != "external" || l.submits != 0) || !external && (st.State != "online" || l.submits != 1) {
				t.Fatal(st.State, l.submits)
			}
			t.Log("virtual start times", tries, "public", external, "submits", l.submits)
		})
	}
}
func TestColdBootWaitScope(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{}
		l.onOpen = func(_ context.Context, _ int) error { return &discoveryDNSError{l.Device()} }
		r := run(t, newMemory(), l, true)
		advanceClock(5*time.Minute + 15*time.Second)
		if d := time.Until(r.e.wake); d < 4*time.Minute {
			t.Fatalf("unbounded startup fast retries: %v", d)
		}
		if l.submits != 0 {
			t.Fatal("submitted")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{onOpen: func(_ context.Context, _ int) error { return errNoPortal }}
		r := run(t, newMemory(), l, true)
		advanceClock(19 * time.Second)
		if d := time.Until(r.e.wake); d < 30*time.Second || d > 36*time.Second {
			t.Fatalf("non-DNS backoff changed: %v", d)
		}
	})
}
func TestDNSBindingWake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		old := adapter{Name: "ethernet", Index: 7, IP: "192.0.2.2", Gateway: "192.0.2.1"}
		e, _ := newEngine(newMemory(), nil, true)
		after := time.Now().Add(71 * time.Second)
		e.dnsBinding, e.wake, e.failures = old, after, 5
		now := old
		lookup := func(string) (adapter, error) { return now, nil }
		e.dnsNetworkChange(7, lookup)
		now.Gateway = "192.0.2.3"
		e.dnsNetworkChange(18, lookup)
		if e.wake != after || e.failures != 5 {
			t.Fatal("noise advanced admission")
		}
		e.dnsNetworkChange(7, lookup)
		if !e.wake.Equal(time.Now()) || e.failures != 0 {
			t.Fatal("new selected tuple did not advance")
		}
		e.wake = after
		now.Gateway = ""
		e.dnsNetworkChange(7, lookup)
		if e.wake != after {
			t.Fatal("partial binding allowed")
		}
		now.Gateway = "192.0.2.3"
		e.dnsNetworkChange(7, lookup)
		if !e.wake.Equal(time.Now()) {
			t.Fatal("same binding regained but not noticed")
		}
		for _, protect := range []func(*engine){func(e *engine) { e.current.PendingUntil = 1 }, func(e *engine) { e.current.Rejected = true }, func(e *engine) { e.current.ManualStop = true }, func(e *engine) { e.owned = true }, func(e *engine) { e.retiring = true }, func(e *engine) { e.stopping = true }, func(e *engine) { e.op = submitting }} {
			cp := *e
			cp.wake = after
			cp.dnsBinding = old
			protect(&cp)
			cp.dnsNetworkChange(0, lookup)
			if cp.wake != after {
				t.Fatal("guard bypassed")
			}
		}
	})
}

func TestColdRouteLossBreaksDNSStreak(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{}
		l.onOpen = func(_ context.Context, n int) error {
			if n == 5 {
				return errLink
			}
			return &discoveryDNSError{l.Device()}
		}
		r := run(t, newMemory(), l, true)
		for _, d := range []time.Duration{2, 5, 5, 5} {
			advanceClock(d * time.Second)
		}
		if !strings.Contains(r.state().Message, "网卡或地址暂不可用") {
			t.Fatal("old failure count survived a missing binding")
		}
		advanceClock(2 * time.Second)
		if !strings.Contains(r.state().Message, "2 秒后重试") || l.submits != 0 {
			t.Fatal("first retry on ready route not reset")
		}
	})
}

func TestRetryPolicy(t *testing.T) {
	for i := 0; i < quickDNSAttempts; i++ {
		if d := retryDelay(i, true); d < 2*time.Second || d > 5*time.Second {
			t.Fatal("short DNS recovery interval", i, d)
		}
	}
	for _, dns := range []bool{false, true} {
		if d := retryDelay(quickDNSAttempts, dns); d < 5*time.Minute || d > 6*time.Minute {
			t.Fatal("persistent failure must back off", dns, d)
		}
	}
}

func TestDNSRecoveryAfterOnline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var opens []time.Time
		l := &simulated{}
		l.onProbe = func(_ context.Context, n int) observation {
			if n == 2 || n == 3 {
				return l.captive()
			}
			return observation{online: true}
		}
		l.onOpen = func(_ context.Context, n int) error {
			opens = append(opens, time.Now())
			if n >= 2 && n <= 8 {
				return &discoveryDNSError{l.Device()}
			}
			return nil
		}
		r := run(t, newMemory(), l, false)
		// The same service has already authenticated; no system wake or GUI.
		advanceClock(time.Minute)
		if st := r.state(); st.State != "online" || l.submits != 2 || len(opens) != 9 {
			t.Fatal("unattended DNS recovery", st.State, l.submits, len(opens))
		}
		for i := 2; i < len(opens); i++ {
			want := 5 * time.Second
			if i == 2 {
				want = 2 * time.Second
			}
			if gap := opens[i].Sub(opens[i-1]); gap != want {
				t.Fatal("retry cadence", i, gap, want)
			}
		}
	})
}
