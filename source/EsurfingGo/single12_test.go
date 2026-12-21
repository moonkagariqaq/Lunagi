package main

import (
	"context"
	"esurfing/network"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func hint(r *runner, idx uint32) { r.e.interfaceWake <- idx; synctest.Wait() }

func TestSingle12SameAddressLinkEvent(t *testing.T) {
	for _, router := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			m := newMemory()
			m.p.Router = router
			l := &simulated{delay: 300 * time.Second}
			r := run(t, m, l, true)
			before := r.state().Since
			for i := 0; i < 30; i++ {
				hint(r, 123)
			}
			if l.probes != 1 || len(l.beat) != 0 {
				t.Fatal("healthy noise caused I/O")
			}
			l.onBinding = func(bool) error { return errLink }
			hint(r, 321)
			if r.state().State != "online" {
				t.Fatal("wrong NIC")
			}
			hint(r, 123)
			if r.state().State != "waiting" {
				t.Fatal("missed local link loss")
			}
			advanceClock(10*time.Second + 10*time.Millisecond)
			l.onBinding = nil
			hint(r, 321)
			if len(l.beat) != 0 {
				t.Fatal("unrelated wake")
			}
			at := time.Now()
			hint(r, 123)
			s := r.state()
			if len(l.beat) != 1 || !l.beat[0].Equal(at) || s.State != "online" || s.Since != before || l.probes != 2 || l.submits != 1 || len(l.fresh) != 1 {
				t.Fatal(s, len(l.beat), l.probes)
			}
			if !strings.Contains(strings.Join(m.journal, ";"), "检测中断至本轮开始 10010ms") {
				t.Fatal(m.journal)
			}
			t.Logf("router=%v: matching event→keep %s; fallback still 1990ms away; 1 login", router, l.beat[0].Sub(at))
		})
	}
}

func TestSingle12WakeDuringLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := dropFixture()
		r := run(t, newMemory(), l, true)
		drop(t, r)
		calls := 0
		l.onBinding = func(resume bool) error {
			calls++
			if calls == 1 {
				time.Sleep(200 * time.Millisecond)
				return errLink
			}
			return nil
		}
		hint(r, 123)
		advanceClock(100 * time.Millisecond)
		hint(r, 123)
		advanceClock(100 * time.Millisecond)
		if len(l.beat) != 1 || calls != 2 || r.state().State != "online" {
			t.Fatal("lost or overlapped wake")
		}
	})
}

func TestSingle12FirstRetryOnly(t *testing.T) {
	for _, mode := range []string{"exit", "interface", "storm", "no-signal"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := dropFixture()
				r := run(t, newMemory(), l, true)
				drop(t, r)
				l.onBinding = nil
				l.onProbe = func(ctx context.Context, n int) observation {
					if n == 3 {
						if mode == "exit" || mode == "storm" {
							time.Sleep(120 * time.Millisecond)
						} else {
							time.Sleep(4 * time.Second)
						}
					}
					return observation{online: true}
				}
				l.onBeat = func(n int) (time.Duration, error) {
					if n == 1 || mode == "storm" {
						return 0, &network.AuthResponseError{Reason: "timeout"}
					}
					return l.delay, nil
				}
				hint(r, 123)
				if r.state().State == "online" {
					t.Fatal("unconfirmed")
				}
				advanceClock(120 * time.Millisecond)
				want := 120 * time.Millisecond
				switch mode {
				case "interface":
					hint(r, 123)
				case "no-signal":
					want = 3 * time.Second
					advanceClock(3*time.Second - 120*time.Millisecond)
				}
				if len(l.beat) != 2 || l.beat[1].Sub(l.beat[0]) != want || l.submits != 1 {
					t.Fatal(l.beat)
				}
				t.Log("interval", want)
				if mode == "storm" {
					for i := 0; i < 100; i++ {
						hint(r, 123)
					}
					advanceClock(29 * time.Second)
					if len(l.beat) != 2 || r.state().State == "online" || l.submits != 1 {
						t.Fatal("long backoff broken")
					}
					return
				}
				r.state()
				advanceClock(4 * time.Second)
				if r.state().State != "online" || l.submits != 1 || len(l.beat) != 2 {
					t.Fatal(r.state())
				}
			})
		})
	}
}
func TestSingle12HintCannotAdmit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMemory()
		m.p.PendingUntil = time.Now().Add(time.Minute).Unix()
		l := &simulated{}
		r := run(t, m, l, true)
		hint(r, 123)
		if len(l.fresh) > 0 || l.submits != 0 {
			t.Fatal("bypassed guard")
		}
		r.send(request{Action: "disconnect"})
		hint(r, 123)
		advanceClock(2 * time.Minute)
		if r.state().Desired || l.submits != 0 || len(l.fresh) > 0 {
			t.Fatal("manual stop overridden")
		}
	})
}
