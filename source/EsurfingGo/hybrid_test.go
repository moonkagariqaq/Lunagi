package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func bootRow(provider, kind string, id int, at time.Time) string {
	return fmt.Sprintf("<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='%s'/><EventID>%d</EventID><TimeCreated SystemTime='%s'/></System><EventData><Data Name='BootType'>%s</Data></EventData></Event>", provider, id, at.UTC().Format(time.RFC3339Nano), kind)
}
func TestHybridDiscriminator(t *testing.T) {
	now := time.Now().UTC()
	for _, tt := range []struct {
		kind, provider string
		id             int
		want           bool
	}{
		{"0x1", "Microsoft-Windows-Kernel-Boot", 27, true}, {"1", "Microsoft-Windows-Kernel-Boot", 27, true},
		{"0x0", "Microsoft-Windows-Kernel-Boot", 27, false}, {"2", "Microsoft-Windows-Kernel-Boot", 27, false},
		{"1", "Microsoft-Windows-Kernel-Power", 27, false}, {"1", "Microsoft-Windows-Kernel-Boot", 42, false},
		{"?", "Microsoft-Windows-Kernel-Boot", 27, false},
	} {
		got := hybridBootAt(bootRow(tt.provider, tt.kind, tt.id, now))
		if got.Equal(now) != tt.want {
			t.Fatal(tt, got)
		}
	}
}
func TestHybridRestartsOwnedDirectSessionOnlyOnce(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			l := &simulated{}
			if timeout {
				l.onEnd = func(context.Context) logoutReport {
					l.external = true
					return logoutReport{ack: unconfirmed, detail: "timeout"}
				}
			}
			r := run(t, newMemory(), l, true)
			advanceClock(time.Second)
			when := time.Now()
			r.e.hybridWakeEvents <- when
			s := r.state()
			synctest.Wait()
			s = r.state()
			if l.ended != 1 || len(l.beat) != 1 {
				t.Fatalf("ends=%d beats=%d", l.ended, len(l.beat))
			}
			if timeout {
				if l.submits != 1 || s.State != "external" || !strings.Contains(strings.Join(s.Logs, " "), string(unconfirmed)) {
					t.Fatalf("unconfirmed outcome: %+v %d", s, l.submits)
				}
			} else if l.submits != 2 || s.State != "online" {
				t.Fatal("no normal login", s, l.submits)
			}
			r.e.hybridWakeEvents <- when
			synctest.Wait()
			if l.ended != 1 {
				t.Fatal("replayed event affected new session")
			}
		})
	}
}
func TestHybridDoesNotTouchOtherSessions(t *testing.T) {
	for _, mode := range []string{"manual", "external", "router", "stale", "prelogin", "future", "stopped", "iface"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, l := newMemory(), &simulated{}
				m.p.Router = mode == "router"
				if mode == "external" {
					l.external = true
				}
				r := run(t, m, l, true)
				advanceClock(time.Second)
				if mode == "manual" {
					p := m.p.settings
					p.Automatic = false
					r.send(request{Action: "save", Settings: &p})
				}
				if mode == "stopped" {
					r.send(request{Action: "disconnect"})
				}
				ends, subs := l.ended, l.submits
				at := time.Now()
				switch mode {
				case "stale":
					at = at.Add(-5 * time.Minute)
				case "prelogin":
					at = at.Add(-2 * time.Second)
				case "future":
					at = at.Add(time.Minute)
				}
				if mode == "iface" {
					r.e.interfaceWake <- 123
				} else {
					r.e.hybridWakeEvents <- at
				}
				synctest.Wait()
				if l.ended != ends || l.submits != subs {
					t.Fatal("unwanted refresh", mode, l.ended, l.submits)
				}
			})
		})
	}
}

func TestHybridWaitsForActualBoundRecovery(t *testing.T) {
	for _, switched := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			l := dropFixture()
			r := run(t, newMemory(), l, true)
			advanceClock(time.Second)
			drop(t, r)
			advanceClock(time.Second)
			r.e.hybridWakeEvents <- time.Now()
			synctest.Wait()
			if l.ended != 0 || l.submits != 1 {
				t.Fatal("missing interface was treated as owned")
			}
			if switched {
				l.external = true
				l.onBinding = func(bool) error { return errNewBinding }
			} else {
				l.onBinding = nil
			}
			r.e.interfaceWake <- 123
			synctest.Wait()
			_ = r.state()
			if switched {
				if l.ended != 0 || l.submits != 1 {
					t.Fatal("wrong network logout", l.ended, l.submits)
				}
			} else if l.ended != 1 || l.submits != 2 {
				t.Fatal("no post-restore login", l.ended, l.submits)
			}
		})
	}
}
