package main

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestSingle10Binding(t *testing.T) {
	a := adapter{Name: "fixture", Index: 4, Gateway: "192.0.2.1"}
	a.considerIP(net.ParseIP("169.254.1.1"), true)
	a.considerIP(net.ParseIP("192.0.2.17"), false)
	a.considerIP(net.ParseIP("2001:db8::1"), true)
	if a.IP != "" {
		t.Fatal("premature binding")
	}
	a.considerIP(net.ParseIP("192.0.2.22"), true)
	if a.IP != "192.0.2.22" || !a.matches(a, nil) || a.matches(a, errLink) {
		t.Fatal("bad ready check")
	}
	for _, change := range []func(*adapter){
		func(n *adapter) { n.Index++ }, func(n *adapter) { n.Name = "another" },
		func(n *adapter) { n.IP = "192.0.2.23" }, func(n *adapter) { n.Gateway = "192.0.2.254" },
		func(n *adapter) { n.Gateway = "" },
	} {
		n := a
		change(&n)
		if a.matches(n, nil) {
			t.Fatal("stale binding accepted", n)
		}
	}
	a.Gateway = ""
	if !a.matches(a, nil) {
		t.Fatal("assumed absence of a default gateway means no local route")
	}
}

func TestSingle10Switch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMemory()
		l := &simulated{}
		l.onProbe = func(ctx context.Context, n int) observation {
			if n == 2 {
				return observation{online: true, binding: errNewBinding}
			}
			return observation{online: true}
		}
		l.onOpen = func(ctx context.Context, n int) error {
			switch n {
			case 2:
				if l.closed != 1 || l.ended != 0 {
					t.Error("old binding not discarded locally")
				}
				return errLink
			case 3:
				return errNoPortal
			case 4:
				l.external = true
			}
			return nil
		}
		r := run(t, m, l, true)
		r.send(request{Action: "check"})
		if r.state().State != "waiting" || len(l.fresh) != 2 {
			t.Fatal(r.state())
		}
		r.state() // Synchronize test fixture reads/writes with the owner before the next timer.
		advanceClock(2 * time.Second)
		if l.submits != 1 || len(l.fresh) != 3 {
			t.Fatal("submitted while portal missing")
		}
		r.state() // Synchronize test fixture reads/writes with the owner before the next timer.
		advanceClock(2 * time.Second)
		if r.state().State != "external" || l.submits != 1 || l.ended != 0 {
			t.Fatal("foreign connection modified")
		}
		r.send(request{Action: "disconnect"})
		if l.ended != 0 {
			t.Fatal("logged out on replacement route")
		}
	})
}

func TestSingle10LoginBoundary(t *testing.T) {
	// No address after receiving a ticket: the real link must return before
	// touching the credential path (there is deliberately no protocol client).
	if _, _, e := (&campus{}).Submit(t.Context(), Options{}, &authTiming{}); e != errBeforeLogin {
		t.Fatal(e)
	}
	for _, prior := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			m := newMemory()
			if prior {
				m.p.PendingUntil = time.Now().Add(-time.Minute).Unix()
			}
			before := m.p.PendingUntil
			l := &simulated{failLogin: errBeforeLogin}
			r := run(t, m, l, true)
			if m.p.PendingUntil != before || l.closed != 1 || r.state().State != "waiting" || strings.Contains(r.state().Message, "未知") {
				t.Fatal(r.state())
			}
			l.failLogin = nil
			r.state() // Synchronize test fixture reads/writes with the owner before the next timer.
			advanceClock(2 * time.Second)
			if len(l.fresh) != 2 || l.fresh[1] != prior || r.state().State != "online" {
				t.Fatal("no fresh admission", l.fresh)
			}
		})
	}
	for _, err := range []error{context.DeadlineExceeded, errors.New("binding/changed"), errors.New("binding/before_login")} {
		synctest.Test(t, func(t *testing.T) {
			m := newMemory()
			l := &simulated{failLogin: err}
			r := run(t, m, l, true)
			r.send(request{Action: "check"})
			advanceClock(59 * time.Second)
			if m.p.PendingUntil == 0 || l.submits != 1 || len(l.fresh) != 1 {
				t.Fatal("replayed possibly sent login")
			}
		})
	}
}
