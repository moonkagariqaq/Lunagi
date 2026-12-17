package main

import (
	"context"
	"esurfing/network"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestSingle6MonitorEvidence(t *testing.T) {
	for _, tc := range []struct {
		name           string
		public, portal bool
	}{
		{"both", false, true}, {"different", false, false}, {"slow-peer", false, false}, {"mixed-204", false, false}, {"empty", false, false}, {"backup-public", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var httpCalls, httpsCalls atomic.Int32
				const pair = "wlanacip=192.0.2.1&wlanuserip=192.0.2.2"
				transport := fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
					httpCalls.Add(1)
					if r.Method != http.MethodGet || r.URL.Scheme != "http" || r.Body != nil {
						t.Error("unexpected discovery request")
					}
					secondary := strings.Contains(r.URL.Host, "vivo")
					if secondary && tc.name == "slow-peer" {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					if tc.name == "empty" || secondary && tc.name == "mixed-204" {
						return &http.Response{StatusCode: 204, Request: r, Body: http.NoBody}, nil
					}
					q := pair
					if secondary && tc.name == "different" {
						q = strings.Replace(q, ".2.2", ".2.3", 1)
					}
					return &http.Response{StatusCode: 302, Request: r, Body: http.NoBody, Header: http.Header{"Location": {"http://192.0.2.12:7001/index.cgi?" + q}}}, nil
				})
				stalled := func(ctx context.Context) bool { httpsCalls.Add(1); <-ctx.Done(); return false }
				backup := stalled
				if tc.public {
					backup = func(context.Context) bool { httpsCalls.Add(1); time.Sleep(2250 * time.Millisecond); return true }
				}
				entry, _ := url.Parse("http://192.0.2.12:7001/index.cgi")
				got := monitorExit(t.Context(), true, stalled, backup, transport, entry)
				wantCalls := int32(2)
				if tc.name == "empty" {
					wantCalls = 1
				}
				synctest.Wait()
				if httpCalls.Load() != wantCalls || httpsCalls.Load() != 2 || got.online != tc.public || (got.portal.hint.Query != "") != tc.portal {
					t.Fatal(got, httpCalls.Load(), httpsCalls.Load())
				}
			})
		})
	}
}

// Test the same boundary used by openCampus, including denial before any
// protocol request, not just the parser. Never touch a real network.
func TestSingle6NoSubmission(t *testing.T) {
	const origin = "http://192.0.2.12:7001"
	const ac = "wlanacip=192.0.2.1"
	const pair = ac + "&wlanuserip=192.0.2.2"
	for _, name := range []string{"unknown", "204", "conflict", "foreign", "changed", "ac-pending", "ac-conflict", "ac-invalid-user", "ac-no-address", "user-conflict", "foreign-auth", "wrong-path", "foreign-ticket", "alias-no-echo", "alias-wrong-user", "alias-wrong-ac", "alias-foreign-auth", "alias-foreign-ticket", "alias-alone"} {
		t.Run(name, func(t *testing.T) {
			entry, _ := url.Parse(origin + "/index.cgi")
			var reads atomic.Int32
			transport := fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.Scheme != "http" || r.Method != "GET" || r.Body != nil || r.URL.Path != "/generate_204" {
					t.Error("unexpected request")
				}
				target := origin + "/index.cgi?" + pair
				code := 302
				if strings.HasPrefix(name, "ac-") {
					target = origin + "/index.cgi?" + ac
				}
				if strings.HasPrefix(name, "alias-") {
					target = "https://landing.example.org/start?" + pair
				}
				if strings.Contains(r.URL.Host, "vivo") {
					switch name {
					case "alias-alone":
						return nil, http.ErrHandlerTimeout
					case "unknown":
						code = 200
					case "204":
						code = 204
					case "conflict":
						target += "1"
					case "foreign":
						target = strings.Replace(target, ".2.12:", ".2.13:", 1)
					}
				}
				return &http.Response{StatusCode: code, Body: http.NoBody, Request: r, Header: http.Header{"Location": {target}}}, nil
			})
			mode, _ := network.ParseLegacyHTTP(origin)
			client := &Client{legacy: mode, httpClient: &http.Client{Transport: fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
				reads.Add(1)
				if r.Method != "GET" || r.URL.Path != "/index.cgi" || r.URL.Host != "192.0.2.12:7001" || r.URL.RawQuery == ac {
					t.Error("unexpected negotiation or request")
					return nil, errDenied
				}
				auth, ticket, q := origin+"/auth.cgi", origin+"/ticket.cgi", ac
				switch name {
				case "alias-foreign-auth":
					q = pair
					auth = "https://landing.example.org/auth.cgi"
				case "alias-foreign-ticket":
					q = pair
					ticket = "https://landing.example.org/ticket.cgi"
				case "alias-wrong-user":
					q = pair + "1"
				case "alias-wrong-ac":
					q = strings.Replace(pair, ".2.1", ".2.3", 1)
				case "ac-invalid-user":
					q = ac + "&wlanuserip=127.0.0.1"
				case "ac-conflict":
					q += "1"
				case "user-conflict":
					q = pair + "1"
				case "foreign-auth":
					auth = "http://192.0.2.13:7001/auth.cgi"
				case "wrong-path":
					auth = origin + "/other"
				case "foreign-ticket":
					ticket = "http://192.0.2.13:7001/ticket.cgi"
				}
				body := fmt.Sprintf("<!--//config.campus.js.chinatelecom.com<auth-url>%s</auth-url><ticket-url>%s?%s</ticket-url>//config.campus.js.chinatelecom.com-->", auth, ticket, q)
				return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			l := &campus{protocol: client, nic: adapter{IP: "192.0.2.2"}}
			tm := authTiming{}
			l.entry = entry
			online, err := l.admit(t.Context(), func() network.PortalEvidence { return network.PortalQuery(t.Context(), transport, l.entry) }, func() bool { return name != "changed" }, name == "ac-pending", portalSample{}, &tm)
			if online != (name == "204") || (err == nil) != online || tm.tickets != 0 || tm.login != 0 || tm.negotiation != 0 {
				t.Fatal(online, err, tm)
			}
			switch name {
			case "alias-alone", "unknown", "204", "conflict", "foreign", "changed", "ac-pending":
				if reads.Load() != 0 {
					t.Fatal("unexpected portal request")
				}
			default:
				if reads.Load() == 0 {
					t.Fatal("missed config check")
				}
			}
		})
	}
}
