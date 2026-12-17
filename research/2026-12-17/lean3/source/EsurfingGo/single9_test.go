package main

import (
	"context"
	"esurfing/network"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// Read only a local interface identity for the binding check. The POST is
// routed to loopback, and both public transports are in-memory traps.
func TestSingle9End(t *testing.T) {
	var nic adapter
	names, _ := net.Interfaces()
	for _, n := range names {
		if found, err := bindingFor(n.Name); err == nil {
			nic = found
			break
		}
	}
	if nic.Name == "" {
		t.Skip("no active IPv4 interface for binding guard")
	}
	for _, tc := range []struct {
		name string
		want logoutResult
	}{
		{"ack", acknowledged}, {"timeout", unconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var probes, posts atomic.Int32
			trap := &http.Client{Transport: fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
				probes.Add(1)
				<-r.Context().Done()
				return nil, r.Context().Err()
			})}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				posts.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				if tc.want == unconfirmed {
					select {
					case <-r.Context().Done():
					case <-time.After(5 * time.Second):
						t.Error("client did not retire request")
					}
					return
				}
				time.Sleep(54 * time.Millisecond)
				w.Header().Set("Error-Code", "0")
				w.WriteHeader(200)
			}))
			defer srv.Close()
			const origin = "http://192.0.2.12:7001"
			mode, _ := network.ParseLegacyHTTP(origin)
			hc, err := mode.Client(&http.Transport{DialContext: func(ctx context.Context, n, a string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer hc.CloseIdleConnections()
			c := &Client{legacy: mode, httpClient: hc, termURL: origin + "/term.cgi?private=redact"}
			c.states = newAttempt()
			c.session.initialize([]byte(fakeFrame()), true)
			c.states.algoID = c.session.GetAlgoID()
			c.states.logged = true
			c.states.ticket = "fake-ticket"
			l := &campus{nic: nic, protocol: c, exit: trap}
			start := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), logoutBudget)
			defer cancel()
			got := l.End(ctx)
			t.Logf("End=%v, POST=%d, exit probes=%d, %s", time.Since(start), posts.Load(), probes.Load(), got.detail)
			if probes.Load() != 0 || posts.Load() != 1 || got.ack != tc.want || strings.Contains(got.detail, "redact") || strings.Contains(got.detail, "fake-ticket") {
				t.Fatal(got)
			}
		})
	}
}

func TestSingle9Stop(t *testing.T) {
	for _, mode := range []string{"ack", "unconfirmed", "external"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := &simulated{external: mode == "external"}
				l.onEnd = func(ctx context.Context) logoutReport {
					if mode == "ack" {
						time.Sleep(54 * time.Millisecond)
						return logoutReport{ack: acknowledged}
					}
					<-ctx.Done()
					return logoutReport{ack: unconfirmed}
				}
				m := newMemory()
				r := run(t, m, l, true)
				probes := l.probes
				r.send(request{Action: "disconnect"})
				want, n := string(acknowledged), 1
				switch mode {
				case "ack":
					advanceClock(54 * time.Millisecond)
				case "unconfirmed":
					advanceClock(logoutBudget)
					want = string(unconfirmed)
				case "external":
					want, n = "已停止 · 无本机已确认会话", 0
				}
				if s := r.state(); s.Running || s.Desired || s.State != "idle" || s.Message != want || !m.p.ManualStop || l.ended != n || l.closed != 1 {
					t.Fatal(s)
				}
				advanceClock(time.Minute)
				if l.probes != probes || l.submits != n || len(l.fresh) != 1 {
					t.Fatal("work after stop")
				}
				r.close()
			})
		})
	}
	if r := (&campus{}).End(t.Context()); r.ack != unconfirmed || !strings.Contains(r.detail, "网卡已变化") {
		t.Fatal(r)
	}
	if status, _ := (&Client{}).Term(t.Context()); status != unconfirmed {
		t.Fatal(status)
	}
}
