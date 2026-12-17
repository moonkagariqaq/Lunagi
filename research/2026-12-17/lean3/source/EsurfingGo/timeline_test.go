package main

import (
	"context"
	"esurfing/cipher"
	"esurfing/network"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the real wire client on loopback. Only public connectivity probes
// and address discovery are simulated. No traffic leaves this machine.
func TestLoginTimeline(t *testing.T) {
	const origin = "http://192.0.2.12:7001"
	const ac = "wlanacip=192.0.2.1"
	const pair = ac + "&wlanuserip=192.0.2.2"
	for _, tc := range []struct {
		name   string
		router bool
	}{
		{"both", true}, {"both", false}, {"single", true}, {"single", false}, {"mixed", true}, {"landing", true}, {"landing", false}, {"recovery", true}, {"recovery", false},
	} {
		t.Run(fmt.Sprintf("%s/router=%t", tc.name, tc.router), func(t *testing.T) {
			t.Parallel()
			codec, _ := cipher.NewCipher(observedID)
			requests := make(chan string, 12)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(30 * time.Millisecond)
				raw, _ := io.ReadAll(r.Body)
				switch {
				case r.URL.Path == "/index.cgi":
					requests <- "portal"
					if r.URL.RawQuery != pair || r.Method != http.MethodGet || len(raw) != 0 {
						t.Error("unexpected portal request")
					}
					q := ac
					if tc.name == "landing" || tc.name == "recovery" {
						q = pair
					}
					fmt.Fprintf(w, "<!--//config.campus.js.chinatelecom.com<auth-url>%s/auth.cgi</auth-url><ticket-url>%s/ticket.cgi?%s</ticket-url>//config.campus.js.chinatelecom.com-->", origin, origin, q)
				case string(raw) == network.InitialID:
					requests <- "negotiation"
					w.Header().Set("Error-Code", "200")
					fmt.Fprint(w, fakeFrame())
				case r.URL.Path == "/ticket.cgi":
					requests <- "ticket"
					fmt.Fprint(w, codec.Encrypt("<response><response-code>0</response-code><ticket>fixture-ticket</ticket></response>"))
				case r.URL.Path == "/auth.cgi" && strings.Contains(codec.Decrypt(string(raw)), "<passwd>"):
					requests <- "login"
					fmt.Fprint(w, codec.Encrypt("<response><term-url>"+origin+"/term.cgi</term-url></response>"))
				case r.URL.Path == "/auth.cgi":
					requests <- "heartbeat"
					fmt.Fprint(w, codec.Encrypt("<response><interval>300</interval></response>"))
				default:
					t.Error("unexpected path")
				}
			}))
			defer srv.Close()
			base := &http.Transport{DialContext: func(ctx context.Context, n, addr string) (net.Conn, error) {
				if addr != "192.0.2.12:7001" {
					return nil, fmt.Errorf("unexpected address")
				}
				return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
			}}
			mode, _ := network.ParseLegacyHTTP(origin)
			hc, _ := mode.Client(base)
			defer hc.CloseIdleConnections()
			c := &Client{legacy: mode, httpClient: hc}
			ctx := t.Context()
			start := time.Now()

			var visits atomic.Int32
			transport := fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
				visits.Add(1)
				if r.URL.Scheme != "http" || r.Method != "GET" || r.Body != nil {
					t.Error("unexpected prelogin request")
				}
				time.Sleep(30 * time.Millisecond)
				loc := origin + "/index.cgi?" + pair
				if tc.name == "landing" || tc.name == "recovery" {
					loc = "https://landing.example.org/login?" + pair + "&unused=secret"
				}
				if strings.Contains(r.URL.Host, "vivo") {
					switch tc.name {
					case "single":
						return nil, http.ErrHandlerTimeout
					case "mixed":
						loc = origin + "/index.cgi?" + ac
					}
				}
				return &http.Response{StatusCode: 302, Request: r, Header: http.Header{"Location": {loc}}, Body: http.NoBody}, nil
			})
			entry, _ := url.Parse(origin + "/index.cgi")
			l := &campus{protocol: c, router: tc.router}
			tm := authTiming{}
			l.entry = entry
			var sample portalSample
			if tc.name == "recovery" {
				l.nic = adapter{Name: "wire", Index: 1, IP: "192.0.2.2", Gateway: "192.0.2.1"}
				no := func(context.Context) bool { return false }
				sample = monitorExit(ctx, true, no, no, transport, entry).portal
				sample.nic = l.nic
				if !sample.hint.RequireEcho || !sample.usable(l.nic) {
					t.Fatal("missing recovery evidence")
				}
			}
			online, err := l.admit(ctx, func() network.PortalEvidence { return network.PortalQuery(ctx, transport, entry) }, func() bool { return true }, false, sample, &tm)
			if tc.name == "recovery" && (visits.Load() != 2 || !strings.HasPrefix(tm.discovery, "恢复复用/") || !c.requireAddressEcho || entry.RawQuery != "") {
				t.Fatal("discovery replay or lost echo")
			}
			if online || err != nil || c.states.ticket != "fixture-ticket" || tm.tickets != 1 || len(requests) != 3 {
				t.Fatal(online, err, tm)
			}
			line := tm.summary("测试", start)
			if tm.discovery == "" || strings.Contains(line, "secret") || strings.Contains(line, "192.0.") || strings.Contains(line, "example.org") {
				t.Fatal(line)
			}
			elapsed := time.Since(start)
			primary := func(context.Context) bool { time.Sleep(30 * time.Millisecond); return true }
			c.confirmLegacy = func() bool {
				ok, _ := probeWithDelay(ctx, false, primary, primary, nil, 150*time.Millisecond)
				return ok
			}
			err = c.login(ctx, Options{LoginUser: "fixture", LoginPassword: "fixture-secret"})
			err = c.finishLogin(ctx, func() bool { return true }, err)
			total := time.Since(start)
			if err != nil || !c.inferred || !c.states.logged || len(requests) != 5 {
				t.Fatal(err, len(requests))
			}
			for _, want := range []string{"portal", "negotiation", "ticket", "login", "heartbeat"} {
				if <-requests != want {
					t.Fatal(want)
				}
			}
			t.Logf("HTTP=%v through_ticket=%v login_and_verify=%v total=%v", tm.address, elapsed, total-elapsed, total)
		})
	}
}
