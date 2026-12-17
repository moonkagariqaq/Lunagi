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

// Exercise the real legacy response parser on a local loopback only.
func TestSingle2TermEvidence(t *testing.T) {
	for _, tt := range []struct {
		header string
		ack    logoutResult
		reason string
	}{
		{"0", acknowledged, "Error-Code=0 ack"},
		{"", unconfirmed, "Error-Code=- empty_body"},
		{"3", unconfirmed, "Error-Code=3 empty_body"},
		{"unsafe-secret", unconfirmed, "Error-Code=- ambiguous_header"},
	} {
		t.Run(tt.header, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				if tt.header != "" {
					w.Header().Set("Error-Code", tt.header)
				}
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
			c := &Client{legacy: mode, httpClient: hc, termURL: origin + "/term.cgi?private=unsafe-secret"}
			c.states = newAttempt()
			c.session.initialize([]byte(fakeFrame()), true)
			c.states.algoID = c.session.GetAlgoID()
			c.states.logged = true
			c.states.ticket = "fake-ticket"
			ack, detail := c.Term(t.Context())
			if ack != tt.ack || detail != "HTTP=200 "+tt.reason || calls.Load() != 1 || strings.Contains(detail, "unsafe-secret") {
				t.Fatal(ack, detail, calls.Load())
			}
		})
	}
}
func TestSingle2NoPrematureConnecting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMemory()
		l := &simulated{onOpen: func(_ context.Context, n int) error {
			if n <= 2 {
				return errLink
			}
			time.Sleep(time.Second)
			return nil
		}, onSubmit: func(context.Context) error { time.Sleep(time.Second); return nil }}
		r := run(t, m, l, true)
		for i := 0; i < 3; i++ {
			if i > 0 {
				advanceClock(2 * time.Second)
			}
			s := r.state()
			if s.State != "waiting" || strings.Contains(strings.Join(s.Logs, "/"), "正在登录") {
				t.Fatal(s)
			}
		}
		advanceClock(time.Second)
		if s := r.state(); s.State != "connecting" {
			t.Fatal(s)
		}
		advanceClock(time.Second)
		logs := strings.Join(r.state().Logs, "/")
		online := r.state().State == "online"
		r.close()
		if !online || l.submits != 1 || strings.Count(logs, "等待网络恢复") != 1 || strings.Count(logs, "正在登录") != 1 || strings.Count(logs, "认证耗时(ms)") != 1 || !strings.Contains(logs, "总计=2000") || strings.Contains(logs, "mock_a") || strings.Contains(logs, "fixture-secret") {
			t.Fatal(logs)
		}
	})
}
func TestSingle6Timing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		time.Sleep(100 * time.Millisecond)
		tm := authTiming{address: 100 * time.Millisecond, portal: 20 * time.Millisecond, negotiation: 30 * time.Millisecond, ticket: 40 * time.Millisecond, login: 80 * time.Millisecond, attempts: 1}
		time.Sleep(170 * time.Millisecond)
		tm.submitted = time.Now()
		time.Sleep(30 * time.Millisecond)
		line := tm.summary("已出网", start)
		for _, want := range []string{"总计=300", "HTTP发现=100", "门户=20 协商=30 取票=40", "登录=80", "等待出网=30"} {
			if !strings.Contains(line, want) || strings.Contains(line, "secret") {
				t.Fatal(line)
			}
		}
	})
}
