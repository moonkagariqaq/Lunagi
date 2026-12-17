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
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSingle6ConfiguredEntry(t *testing.T) {
	const origin = "http://192.0.2.12:7001"
	const entry = origin + "/index.cgi?wlanacip=192.0.2.1&wlanuserip=192.0.2.2"
	for _, scenario := range []string{"ok", "unmapped", "failed-config", "wrong-ip", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			var gets, negotiations, tickets atomic.Int32
			local, _ := cipher.NewCipher(observedID)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host != "192.0.2.12:7001" {
					t.Error("foreign request")
				}
				if r.URL.Path == "/index.cgi" {
					gets.Add(1)
					addr := "192.0.2.1"
					if scenario == "wrong-ip" {
						addr = "192.0.2.11"
					}
					if scenario == "failed-config" {
						w.WriteHeader(503)
						return
					}
					fmt.Fprintf(w, "<!--//config.campus.js.chinatelecom.com<auth-url>%s/auth.cgi</auth-url><ticket-url>%s/ticket.cgi?wlanacip=%s</ticket-url>//config.campus.js.chinatelecom.com-->", origin, origin, addr)
					return
				}
				if r.URL.Path != "/ticket.cgi" {
					t.Error("login not allowed")
					return
				}
				body, _ := io.ReadAll(r.Body)
				if string(body) == network.InitialID {
					n := negotiations.Add(1)
					w.Header().Set("Error-Code", "200")
					if scenario == "unmapped" && n == 1 {
						fmt.Fprint(w, strings.Replace(fakeFrame(), observedID, "DF4FF2CD-3387-4377-9A91-E90E05081073", 1))
					} else {
						fmt.Fprint(w, fakeFrame())
					}
					return
				}
				tickets.Add(1)
				fmt.Fprint(w, local.Encrypt("<response><response-code>0</response-code><ticket>fixture-ticket</ticket></response>"))
			}))
			defer srv.Close()
			mode, _ := network.ParseLegacyHTTP(origin)
			hc, _ := mode.Client(&http.Transport{DialContext: func(ctx context.Context, n, a string) (net.Conn, error) {
				if a != "192.0.2.12:7001" {
					return nil, fmt.Errorf("unexpected address")
				}
				return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
			}})
			defer hc.CloseIdleConnections()
			c := &Client{legacy: mode, httpClient: hc}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			valid := func() bool { return ctx.Err() == nil }
			if scenario == "cancel" {
				cancel()
			}
			tm := authTiming{}
			err := c.acquireTicket(ctx, entry, valid, &tm)
			if scenario == "failed-config" || scenario == "wrong-ip" || scenario == "cancel" {
				if err == nil || negotiations.Load() != 0 || tickets.Load() != 0 {
					t.Fatal("unexpected wire action")
				}
				return
			}
			rounds := int32(1)
			if scenario == "unmapped" {
				rounds = 2
				if tm.reasons != unmappedRetry || tm.retry != 0 {
					t.Fatal(tm)
				}
			}
			if err != nil || gets.Load() != rounds || negotiations.Load() != rounds || tickets.Load() != 1 || tm.tickets != 1 || tm.attempts != int(rounds) || c.states.ticket != "fixture-ticket" {
				t.Fatal(err, gets.Load(), negotiations.Load(), tickets.Load(), tm)
			}
			s := tm.summary("fixture", time.Now())
			if strings.Contains(s, "192.0.2") || strings.Contains(s, "fixture-ticket") || !strings.Contains(s, "取票次数=1") {
				t.Fatal(s)
			}
		})
	}
}
func TestSingle3RetryPolicy(t *testing.T) {
	for _, reason := range []string{unmappedRetry, repeatedRetry, ticketRetry, "unknown"} {
		for i := 1; i <= 3; i++ {
			d := ticketRetryPause(i, reason)
			if i == 1 && reason == unmappedRetry {
				if d != 0 {
					t.Fatal(d)
				}
			} else if d != 2*time.Second {
				t.Fatal(reason, i, d)
			}
		}
	}
}
