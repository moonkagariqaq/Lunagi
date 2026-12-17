package main

import (
	"context"
	"encoding/json"
	"errors"
	"esurfing/network"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type memoryRepo struct {
	p       profile
	journal []string
	fail    bool
}

func newMemory() *memoryRepo {
	return &memoryRepo{p: profile{settings: settings{
		route: route{Portal: "http://192.0.2.12:7001/index.cgi"}, OwnerSid: "owner", AccountVersion: "rev1",
		User: "mock_a", Password: "fixture-secret", Remember: true, Automatic: true,
	}}}
}
func (m *memoryRepo) read() (profile, error) { return m.p, nil }
func (m *memoryRepo) write(p profile) error {
	if m.fail {
		return errors.New("unavailable")
	}
	m.p = p
	return nil
}
func (m *memoryRepo) log(s string)       { m.journal = append(m.journal, s) }
func (m *memoryRepo) remember(route)     {}
func (m *memoryRepo) totals() (int, int) { return 0, 0 }

type simulated struct {
	previous                       portalSample
	admitted                       []string
	fresh                          []bool
	submits, ended, closed, probes int
	beat                           []time.Time
	delay                          time.Duration
	external                       bool
	failLogin                      error
	onOpen                         func(context.Context, int) error
	onBinding                      func(bool) error
	onBeat                         func(int) (time.Duration, error)
	onProbe                        func(context.Context, int) observation
	onSubmit                       func(context.Context) error
	onEnd                          func(context.Context) logoutReport
}

func (l *simulated) open(ctx context.Context, r route, require bool, previous portalSample, _ *authTiming) (link, bool, error) {
	l.previous = previous
	l.fresh = append(l.fresh, require)
	if l.onOpen != nil {
		if err := l.onOpen(ctx, len(l.fresh)); err != nil {
			return nil, false, err
		}
	}
	return l, l.external, nil
}
func (l *simulated) binding() error {
	if l.onBinding != nil {
		return l.onBinding(false)
	}
	return nil
}
func (l *simulated) Device() adapter { return adapter{Name: "fixture", Index: 123, IP: "192.0.2.2"} }
func (l *simulated) Submit(ctx context.Context, x Options, _ *authTiming) (time.Duration, bool, error) {
	l.submits++
	l.admitted = append(l.admitted, x.LoginUser)
	if l.onSubmit != nil {
		return l.delay, false, l.onSubmit(ctx)
	}
	return l.delay, false, l.failLogin
}
func (l *simulated) Probe(ctx context.Context, a, b bool) observation {
	l.probes++
	if l.onProbe != nil {
		return l.onProbe(ctx, l.probes)
	}
	return observation{online: true}
}
func (l *simulated) Keep(ctx context.Context, resume bool) (time.Duration, error) {
	if l.onBinding != nil {
		if err := l.onBinding(resume); err != nil {
			return 0, err
		}
	}
	l.beat = append(l.beat, time.Now())
	if l.onBeat != nil {
		return l.onBeat(len(l.beat))
	}
	return l.delay, nil
}
func (l *simulated) End(ctx context.Context) logoutReport {
	l.ended++
	if l.onEnd != nil {
		return l.onEnd(ctx)
	}
	return logoutReport{ack: acknowledged}
}
func (l *simulated) Close() { l.closed++ }

type runner struct {
	e    *engine
	stop context.CancelFunc
	done chan struct{}
}

func run(t *testing.T, m *memoryRepo, l *simulated, boot bool) *runner {
	t.Helper()
	if l.delay == 0 {
		l.delay = 43 * time.Second
	}
	e, err := newEngine(m, l.open, true, boot, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &runner{e: e, stop: cancel, done: make(chan struct{})}
	go func() { defer close(r.done); e.loop(ctx, nil) }()
	t.Cleanup(func() { r.close() })
	synctest.Wait()
	return r
}
func (r *runner) close() { r.stop(); <-r.done }
func (r *runner) send(req request) snapshot {
	ch := make(chan snapshot, 1)
	r.e.commands <- call{req: req, reply: ch}
	reply := <-ch
	synctest.Wait()
	return reply
}
func (r *runner) state() snapshot  { return r.send(request{Action: "status"}) }
func advanceClock(d time.Duration) { time.Sleep(d); synctest.Wait() }

func TestOwnerWaitsForActualEgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{onProbe: func(_ context.Context, n int) observation { return observation{online: n > 1} }}
		r := run(t, newMemory(), l, true)
		if s := r.state(); s.State != "checking" || s.Since != 0 {
			t.Fatal("login alone claimed internet")
		}
		advanceClock(4 * time.Second)
		if s := r.state(); s.State != "online" || l.submits != 1 {
			t.Fatal("no single confirmed session", s.State)
		}
		r.send(request{Action: "disconnect"})
		if s := r.state(); s.State != "idle" || s.Desired || s.Running || s.Message != string(acknowledged) || l.ended != 1 || l.closed != 1 {
			t.Fatal("logout and egress conflated", s)
		}
		advanceClock(time.Hour)
		if l.submits != 1 {
			t.Fatal("manual stop reconnected")
		}
	})
}
func TestOwnerExternalDoesNotOwnSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{external: true}
		r := run(t, newMemory(), l, true)
		advanceClock(35 * time.Second)
		if r.state().State != "external" || l.probes != 3 {
			t.Fatal("external")
		}
		r.close()
		if l.ended != 0 || l.submits != 0 || len(l.beat) != 0 || l.closed != 1 {
			t.Fatal("touched another session")
		}
	})
}
func TestOwnerPortalRecoveryAndRebinding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{}
		l.onProbe = func(_ context.Context, n int) observation {
			switch n {
			case 2, 3:
				return l.captive()
			case 5:
				return observation{binding: errNewBinding}
			}
			return observation{online: true}
		}
		r := run(t, newMemory(), l, true)
		advanceClock(15 * time.Second)
		if l.submits != 1 {
			t.Fatal("single captive response triggered another login")
		}
		r.state() // Join observations through the owner before advancing another deadline.
		advanceClock(time.Second)
		if l.submits != 2 || r.state().State != "online" {
			t.Fatal("two portal observations did not recover")
		}
		advanceClock(12 * time.Second)
		if l.submits != 3 || l.closed != 2 || r.state().State != "online" {
			t.Fatal("adapter not rebound")
		}
	})
}
func TestOwnerCredentialRetirement(t *testing.T) {
	for _, forget := range []bool{false, true} {
		for _, beforeTicket := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				m := newMemory()
				l := &simulated{}
				if beforeTicket {
					l.onOpen = func(ctx context.Context, n int) error {
						if n == 1 {
							<-ctx.Done()
							return ctx.Err()
						}
						return nil
					}
				} else {
					l.onProbe = func(_ context.Context, n int) observation {
						if n == 2 {
							return observation{binding: errNewBinding}
						}
						return observation{online: true}
					}
				}
				r := run(t, m, l, true)
				old := m.p.settings
				next := old
				next.User = "mock_b"
				if forget {
					next.User, next.Password = "", ""
					next.Remember = false
				}
				s := r.send(request{Action: "save", Settings: &next})
				if s.Error != "" || s.AccountVersion == old.AccountVersion {
					t.Fatal("save")
				}
				if r.send(request{Action: "save", Settings: &old}).Error == "" {
					t.Fatal("accepted stale write")
				}
				advanceClock(20 * time.Second)
				expected := ""
				if !beforeTicket {
					expected += "mock_a"
				}
				if !forget {
					expected += "mock_b"
				}
				if strings.Join(l.admitted, "") != expected {
					t.Fatalf("forget=%v beforeTicket=%v: %v", forget, beforeTicket, l.admitted)
				}
				if forget && (m.p.User != "" || m.p.Password != "" || m.p.Automatic || r.state().Desired) {
					t.Fatal("forgotten account reused")
				}
				body, _ := json.Marshal(r.state())
				for _, secret := range []string{"mock_a", "mock_b", "fixture-secret"} {
					if strings.Contains(string(body)+strings.Join(m.journal, ""), secret) {
						t.Fatal("credential disclosed")
					}
				}
			})
		}
	}
}
func TestOwnerLateLoginOnDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMemory()
		l := &simulated{onSubmit: func(c context.Context) error { <-c.Done(); return nil }}
		r := run(t, m, l, true)
		if m.p.PendingUntil == 0 || l.submits != 1 {
			t.Fatal("submission not protected")
		}
		r.send(request{Action: "disconnect"})
		if s := r.state(); s.Running || s.Desired || l.ended != 1 || l.closed != 1 || m.p.PendingUntil != 0 {
			t.Fatal("late success abandoned", s)
		}
	})
}
func TestOwnerUnknownSurvivesRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMemory()
		l := &simulated{failLogin: errors.New("lost reply")}
		r := run(t, m, l, true)
		if m.p.PendingUntil == 0 || l.submits != 1 {
			t.Fatal("missing marker")
		}
		r.close()
		l.failLogin = nil
		l.onOpen = func(ctx context.Context, n int) error {
			if n == 2 {
				return errNoPortal
			}
			return nil
		}
		r = run(t, m, l, false)
		r.send(request{Action: "check"})
		advanceClock(59 * time.Second)
		if l.submits != 1 || len(l.fresh) != 1 {
			t.Fatal("premature replay")
		}
		r.state() // Join observations through the owner before advancing another deadline.
		advanceClock(time.Second)
		if l.submits != 1 || len(l.fresh) != 2 || !l.fresh[1] {
			t.Fatal("no fresh portal requirement")
		}
		r.state() // Join observations through the owner before advancing another deadline.
		advanceClock(3 * time.Second)
		if l.submits != 2 || !l.fresh[2] || m.p.PendingUntil != 0 {
			t.Fatal("not recovered")
		}
	})
}
func TestOwnerManualDisconnectAndExplicitDenial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMemory()
		l := &simulated{failLogin: errDenied}
		r := run(t, m, l, true)
		if r.state().State != "rejected" || !m.p.Rejected {
			t.Fatal("rejection")
		}
		r.close()
		r = run(t, m, l, true)
		advanceClock(time.Hour)
		if l.submits != 1 {
			t.Fatal("retried rejected account")
		}
		l.failLogin = nil
		r.send(request{Action: "connect"})
		if l.submits != 2 {
			t.Fatal("explicit retry ignored")
		}
		r.send(request{Action: "disconnect"})
		r.close()
		r = run(t, m, l, false)
		if l.submits != 2 || r.state().Desired {
			t.Fatal("service restart ignored manual disconnect")
		}
		r.close()
		r = run(t, m, l, true)
		if !r.state().Desired || l.submits != 3 {
			t.Fatal("new boot did not auto-start")
		}
	})
}
func TestOwnerSecureWriteAndTransientCredential(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMemory()
		m.fail = true
		l := &simulated{}
		r := run(t, m, l, true)
		if l.submits != 0 {
			t.Fatal("submitted without durable guard")
		}
		m.fail = false
		r.send(request{Action: "disconnect"})
		s := m.p.settings
		s.Remember = false
		s.AccountVersion = r.send(request{Action: "save", Settings: &s}).AccountVersion
		r.send(request{Action: "connect", Settings: &s})
		if l.submits != 1 || m.p.Remember || m.p.Password != "" || m.p.User != "" || m.p.Automatic {
			t.Fatal("temporary secret persisted")
		}
		r.send(request{Action: "disconnect"})
		if r.e.temporary.LoginPassword != "" {
			t.Fatal("temporary password retained")
		}
	})
}
func TestOwnerHeartbeatIndependentOfSlowProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		l := &simulated{delay: 43 * time.Second}
		l.onProbe = func(c context.Context, n int) observation {
			if n > 1 {
				select {
				case <-c.Done():
					return observation{}
				case <-time.After(12 * time.Second):
				}
			}
			return observation{online: true}
		}
		l.onBeat = func(n int) (time.Duration, error) {
			if n == 1 {
				return 0, &network.AuthResponseError{Reason: "timeout"}
			}
			return 7 * time.Second, nil
		}
		r := run(t, newMemory(), l, true)
		advanceClock(time.Minute)
		if l.submits != 1 || len(l.beat) != 4 || r.state().Heartbeat == 0 {
			t.Fatal("wrong cadence", l.beat)
		}
		for i, sec := range []int{43, 46, 53, 60} {
			if l.beat[i].Sub(start) != time.Duration(sec)*time.Second {
				t.Fatal("heartbeat drift")
			}
		}
	})
}
func TestOwnerHealthyVirtualDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{delay: 180 * time.Second}
		r := run(t, newMemory(), l, true)
		advanceClock(24 * time.Hour)
		t.Logf("virtual 24h: opens=%d submits=%d heartbeats=%d egress rounds=%d", len(l.fresh), l.submits, len(l.beat), l.probes)
		if l.submits != 1 || len(l.beat) != 480 || l.probes != 7201 || r.state().State != "online" {
			t.Fatal("healthy cadence")
		}
	})
}
func TestGUIContract(t *testing.T) {
	var p profile
	raw := `{"Smart":true,"Portal":"http://121.8.177.212:7001/index.cgi","AccountVersion":"rev","OwnerSid":"sid","Automatic":true,"Remember":true,"User":"user","Password":"mock","PendingUntil":123}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil || !p.route.valid() || p.PendingUntil != 123 || !p.complete() || !p.Automatic || !p.LegacySmart {
		t.Fatal("WPF profile decode")
	}
	b, _ := json.Marshal(p)
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m["Portal"] != p.Portal || m["OwnerSid"] != "sid" || m["AccountVersion"] != "rev" {
		t.Fatal("WPF profile encode")
	}
}
func TestOwnerExternalLossRechecksApprovedRoute(t *testing.T) {
	for _, pending := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			m := newMemory()
			if pending {
				m.p.PendingUntil = time.Now().Add(-time.Minute).Unix()
			}
			l := &simulated{external: true}
			l.onOpen = func(c context.Context, n int) error {
				if n > 1 {
					l.external = false
					if pending {
						return errNoPortal
					}
				}
				return nil
			}
			l.onProbe = func(ctx context.Context, n int) observation { return observation{online: n > 2} }
			r := run(t, m, l, true)
			advanceClock(17 * time.Second)
			if len(l.fresh) < 2 || l.ended != 0 {
				t.Fatal("no route recheck or logout of foreign session")
			}
			if pending {
				if l.submits != 0 || !l.fresh[1] {
					t.Fatal("unknown login replay")
				}
			} else if l.submits != 1 || r.state().State != "online" {
				t.Fatal("external outage not recovered")
			}
		})
	}
}
func TestOwnerTwoLostHeartbeatsDoNotDropLiveSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{delay: 5 * time.Second}
		l.onBeat = func(n int) (time.Duration, error) {
			if n <= 2 {
				return 0, &network.AuthResponseError{Reason: "connection_closed"}
			}
			return 5 * time.Second, nil
		}
		r := run(t, newMemory(), l, true)
		advanceClock(40 * time.Second)
		if s := r.state(); s.State != "online" || l.submits != 1 || len(l.beat) != 3 {
			t.Fatal("replayed or abandoned session", s.State, l.submits)
		}
	})
}
func TestOwnerJointOutageReacquires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{delay: 12 * time.Second}
		l.onProbe = func(_ context.Context, n int) observation { return observation{online: n == 1 || len(l.fresh) > 1} }
		l.onBeat = func(n int) (time.Duration, error) {
			if n <= 3 {
				return 0, &network.AuthResponseError{Reason: "timeout"}
			}
			return 12 * time.Second, nil
		}
		r := run(t, newMemory(), l, true)
		advanceClock(time.Minute)
		if len(l.fresh) != 2 || l.submits != 2 || r.state().State != "online" {
			t.Fatal("joint outage stuck", len(l.fresh), l.submits, r.state().State)
		}
	})
}
