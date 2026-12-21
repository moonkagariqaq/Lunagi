package main

import (
	"context"
	"errors"
	"esurfing/network"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestSingle11Binding(t *testing.T) {
	old := adapter{Name: "wired", Index: 7, IP: "192.0.2.2", Gateway: "192.0.2.1"}
	if old.compare(adapter{}, errLink) != errLink || old.compare(old, nil) != nil {
		t.Fatal("presence")
	}
	noGW := old
	noGW.Gateway = ""
	if old.compare(noGW, nil) != errLink || noGW.compare(old, nil) != errNewBinding {
		t.Fatal("gateway transition")
	}
	for _, n := range []adapter{{Name: "other", Index: 7, IP: old.IP, Gateway: old.Gateway}, {Name: old.Name, Index: 8, IP: old.IP, Gateway: old.Gateway}, {Name: old.Name, Index: 7, IP: "192.0.2.3"}, {Name: old.Name, Index: 7, IP: old.IP, Gateway: "192.0.2.254"}} {
		if old.compare(n, nil) != errNewBinding {
			t.Fatal("stale binding", n)
		}
	}
	// No protocol client is installed: neither method may attempt network I/O.
	l := &campus{nic: adapter{Name: "fixture-missing-11"}, selection: "fixture-missing-11"}
	if o := l.Probe(t.Context(), false, false); o.binding != errLink || o.online {
		t.Fatal(o)
	}
	if _, e := l.Keep(t.Context(), true); e != errLink {
		t.Fatal(e)
	}
}

func dropFixture() *simulated {
	return &simulated{delay: 300 * time.Second, onProbe: func(_ context.Context, n int) observation {
		if n == 2 {
			return observation{binding: errLink}
		}
		return observation{online: true}
	}, onBinding: func(bool) error { return errLink }}
}
func drop(t *testing.T, r *runner) {
	t.Helper()
	r.send(request{Action: "check"})
	if s := r.state(); s.State != "waiting" || !s.Desired || !s.Running {
		t.Fatal(s)
	}
}

func TestSingle11ShortLossAndWake(t *testing.T) {
	for _, router := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			m := newMemory()
			m.p.Router = router
			l := dropFixture()
			r := run(t, m, l, true)
			initial := r.state()
			advanceClock(6 * time.Second)
			drop(t, r)
			advanceClock(9 * time.Second)
			if len(l.beat) != 0 || l.probes != 2 || l.closed != 0 || l.submits != 1 {
				t.Fatal("sent work to missing interface")
			}
			l.onBinding = nil
			resumeReply := make(chan struct{})
			l.onBeat = func(n int) (time.Duration, error) {
				if n == 1 {
					<-resumeReply // establish happens-before for the pre-heartbeat counter assertion
					time.Sleep(500 * time.Millisecond)
				}
				return 300 * time.Second, nil
			}
			r.send(request{Action: "check"})
			r.send(request{Action: "check"})
			if r.state().State == "online" || l.probes != 2 {
				t.Fatal("online before heartbeat")
			}
			close(resumeReply)
			synctest.Wait()
			advanceClock(500 * time.Millisecond)
			s := r.state()
			if s.State != "online" || s.Since != initial.Since || s.Heartbeat == 0 || len(l.beat) != 1 || l.probes != 3 || l.submits != 1 || l.closed != 0 || len(l.fresh) != 1 {
				t.Fatal(s)
			}
			if strings.Count(strings.Join(m.journal, ";"), "认证耗时") != 1 || strings.Count(strings.Join(m.journal, ";"), "自动恢复") != 1 {
				t.Fatal(m.journal)
			}
			t.Log("router", router, "same session; opens", len(l.fresh), "logins", l.submits, "heartbeats", len(l.beat), "probes", l.probes)
			r.state()
			advanceClock(300 * time.Second)
			if len(l.beat) != 2 || l.submits != 1 {
				t.Fatal("resumed cadence")
			}
		})
	}
}
func TestSingle11UnavailableAtHeartbeat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &simulated{delay: 5 * time.Second, onBinding: func(bool) error { return errLink }}
		r := run(t, newMemory(), l, true)
		advanceClock(5 * time.Second)
		if r.state().State != "waiting" || len(l.beat) != 0 || l.closed != 0 {
			t.Fatal("heartbeat while down")
		}
		l.onBinding = nil
		r.state()
		advanceClock(2 * time.Second)
		if r.state().State != "online" || len(l.beat) != 1 || l.submits != 1 {
			t.Fatal(r.state())
		}
	})
}
func TestSingle11Reacquire(t *testing.T) {
	for _, kind := range []string{"changed", "rejected", "expired", "transient", "portal", "external", "heartbeat_no_egress"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := dropFixture()
				r := run(t, newMemory(), l, true)
				drop(t, r)
				l.onBinding = nil
				switch kind {
				case "changed":
					l.onBinding = func(bool) error { return errNewBinding }
				case "rejected":
					l.onBeat = func(int) (time.Duration, error) { return 0, errors.New("rejected") }
				case "expired":
					l.onBinding = func(bool) error { return errLink }
				case "transient":
					l.onBeat = func(n int) (time.Duration, error) {
						if n == 1 {
							return 0, &network.AuthResponseError{Reason: "timeout"}
						}
						// A fast retry still requires its own positive reply.
						time.Sleep(250 * time.Millisecond)
						return l.delay, nil
					}
				case "portal":
					l.onBeat = func(int) (time.Duration, error) { return 0, &network.AuthResponseError{Reason: "timeout"} }
					l.onProbe = func(_ context.Context, n int) observation {
						if n < 5 {
							return l.captive()
						}
						return observation{online: true}
					}
				case "external":
					l.onBinding = func(bool) error { return errNewBinding }
					l.external = true
				case "heartbeat_no_egress":
					l.onProbe = func(_ context.Context, n int) observation { return observation{online: n >= 4} }
				}
				r.send(request{Action: "check"})
				switch kind {
				case "expired":
					advanceClock(300 * time.Second)
				case "transient":
					if r.state().State == "online" || l.submits != 1 {
						t.Fatal("204 or timeout claimed ownership")
					}
					advanceClock(3 * time.Second)
					if r.state().State != "online" || l.submits != 1 || len(l.beat) != 2 {
						t.Fatal(r.state())
					}
					return
				case "portal":
					advanceClock(4 * time.Second)
				case "external":
					advanceClock(30 * time.Second)
					if r.state().State != "external" || l.submits != 1 || len(l.beat) != 0 || l.ended != 0 || l.probes != 5 {
						t.Fatal("foreign ownership")
					}
					return
				case "heartbeat_no_egress":
					if r.state().State == "online" {
						t.Fatal("heartbeat alone not egress")
					}
					advanceClock(4 * time.Second)
					if r.state().State != "online" || l.submits != 1 {
						t.Fatal(r.state())
					}
					return
				}
				if r.state().State != "online" || len(l.fresh) != 2 || l.submits != 2 || l.closed != 1 || l.ended != 0 {
					t.Fatal(r.state(), len(l.fresh), l.closed, l.submits)
				}
				if (kind == "changed" || kind == "expired") && len(l.beat) != 0 {
					t.Fatal("leaked old session")
				}
			})
		})
	}
}
func TestSingle11StopAndReplace(t *testing.T) {
	for _, op := range []string{"stop", "forget", "account", "route", "prior_change"} {
		t.Run(op, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMemory()
				l := dropFixture()
				r := run(t, m, l, true)
				s := m.p.settings
				s.User = "mock_b"
				if op == "prior_change" {
					r.send(request{Action: "save", Settings: &s})
					r.send(request{Action: "check"})
				} else {
					drop(t, r)
				}
				switch op {
				case "stop":
					r.send(request{Action: "disconnect"})
				case "forget", "account", "route":
					if op == "forget" {
						s.Remember = false
						s.User = ""
						s.Password = ""
					}
					if op == "route" {
						s = m.p.settings
						s.Network = "new"
					}
					r.send(request{Action: "save", Settings: &s})
				}
				if op == "stop" || op == "forget" {
					advanceClock(time.Hour)
					if r.state().Desired || l.submits != 1 || len(l.beat) != 0 || l.closed != 1 {
						t.Fatal(r.state())
					}
				} else if r.state().State != "online" || l.closed != 1 || len(l.beat) != 0 || l.submits != 2 || op != "route" && l.admitted[1] != "mock_b" {
					t.Fatal(r.state())
				}
			})
		})
	}
}
func TestSingle11StaleCompletions(t *testing.T) {
	for _, late := range []string{"old_heartbeat", "old_public", "cancelled"} {
		t.Run(late, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := dropFixture()
				l.delay = time.Second
				if late == "old_public" {
					l.onProbe = func(_ context.Context, n int) observation {
						if n == 2 {
							time.Sleep(2 * time.Second)
						}
						return observation{online: true}
					}
				} else {
					l.onBinding = nil
					l.onBeat = func(n int) (time.Duration, error) {
						if n == 1 {
							time.Sleep(2 * time.Second)
							if late == "cancelled" {
								return 0, &network.AuthResponseError{Reason: "cancelled"}
							}
						}
						return 300 * time.Second, nil
					}
				}
				r := run(t, newMemory(), l, true)
				if late == "old_public" {
					r.send(request{Action: "check"})
				}
				advanceClock(time.Second)
				if late != "old_public" {
					drop(t, r)
				}
				r.state()
				advanceClock(1500 * time.Millisecond)
				if s := r.state(); s.State == "online" || s.Heartbeat != 0 || l.closed != 0 || l.submits != 1 {
					t.Fatal(s)
				}
				l.onBinding = nil
				r.state()
				advanceClock(500 * time.Millisecond)
				if s := r.state(); s.State != "online" || s.Heartbeat == 0 || l.submits != 1 {
					t.Fatal(s)
				}
			})
		})
	}
}
