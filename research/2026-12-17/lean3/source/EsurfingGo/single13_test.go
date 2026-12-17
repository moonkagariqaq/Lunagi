package main

import (
	"context"
	"encoding/json"
	"esurfing/network"
	"fmt"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func (l *simulated) captive() observation {
	return observation{portal: portalSample{hint: network.PortalEvidence{Query: "wlanacip=192.0.2.1&wlanuserip=192.0.2.2", RequireEcho: true}, nic: l.Device(), at: time.Now()}}
}

func TestSingle13ImmediateHandoff(t *testing.T) {
	for _, tc := range []string{"same", "rev", "changed", "stale", "incomplete"} {
		t.Run(tc, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := &simulated{}
				l.onProbe = func(ctx context.Context, n int) observation {
					if n == 2 || n == 3 {
						o := l.captive()
						if n == 3 {
							switch tc {
							case "changed":
								o.portal.nic.Gateway = "192.0.2.254"
							case "stale":
								o.portal.at = o.portal.at.Add(-observationMaxAge - time.Millisecond)
							case "incomplete":
								o.portal.hint.Query = "wlanacip=192.0.2.1"
							}
						}
						return o
					}
					return observation{online: true}
				}
				m := newMemory()
				r := run(t, m, l, true)
				if tc == "rev" {
					next := m.p.settings
					next.User = "mock-new"
					if s := r.send(request{Action: "save", Settings: &next}); s.Error != "" {
						t.Fatal(s.Error)
					}
				}
				advanceClock(12 * time.Second)
				if l.submits != 1 {
					t.Fatal("premature retirement")
				}
				r.state() // synchronize test fixture read before the next timer
				advanceClock(4 * time.Second)
				r.state()
				switch tc {
				case "same":
					if l.submits != 2 || !l.previous.usable(l.Device()) || !l.previous.hint.RequireEcho {
						t.Fatal("handoff lost")
					}
				case "rev":
					if l.submits != 2 || l.previous.hint.Query != "" {
						t.Fatal("reused after account change")
					}
				default:
					if l.submits != 1 || l.closed != 0 {
						t.Fatal("invalid evidence retired live session")
					}
				}
			})
		})
	}
}

func TestSingle13DiscardAndRediscover(t *testing.T) {
	l := &simulated{}
	entry, _ := url.Parse("http://192.0.2.12:7001/index.cgi")
	c := &campus{entry: entry, nic: l.Device()}
	for _, tc := range []string{"gateway", "age", "ip", "nic", "public", "partial", "empty"} {
		t.Run(tc, func(t *testing.T) {
			sample := l.captive().portal
			switch tc {
			case "gateway":
				sample.nic.Gateway = "192.0.2.9"
			case "ip":
				sample.nic.IP = "192.0.2.4"
			case "nic":
				sample.nic.Index++
			case "public":
				sample.hint.Public = true
			case "partial":
				sample.hint.Query = "wlanacip=192.0.2.1"
			case "age":
				sample.at = sample.at.Add(-observationMaxAge - time.Second)
			case "empty":
				sample = portalSample{}
			}
			var calls atomic.Int32
			rt := fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
				calls.Add(1)
				return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
			})
			online, err := c.admit(t.Context(), func() network.PortalEvidence { return network.PortalQuery(t.Context(), rt, entry) }, func() bool { return true }, false, sample, &authTiming{})
			if !online || err != nil || calls.Load() != 1 || entry.RawQuery != "" {
				t.Fatal("stale hint or duplicate request")
			}
		})
	}
}

func TestSingle13RouteRoundTrip(t *testing.T) {
	for _, smart := range []bool{false, true} {
		for _, auto := range []bool{false, true} {
			raw := fmt.Sprintf(`{"Smart":%t,"AutoPortalIP":%t,"Automatic":true,"AccountVersion":"v","OwnerSid":"o","PendingUntil":123}`, smart, auto)
			var p profile
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				t.Fatal(err)
			}
			p.normalizeRoute()
			want := auto && !smart
			b, err := json.Marshal(p)
			var old struct {
				Smart, AutoPortalIP, Automatic bool
				AccountVersion, OwnerSid       string
				PendingUntil                   int64
			}
			if err != nil || json.Unmarshal(b, &old) != nil || p.Router != want || (old.AutoPortalIP && !old.Smart) != want || old.AccountVersion != "v" || old.OwnerSid != "o" || !old.Automatic || old.PendingUntil != 123 {
				t.Fatal("legacy profile changed")
			}
		}
	}
}
