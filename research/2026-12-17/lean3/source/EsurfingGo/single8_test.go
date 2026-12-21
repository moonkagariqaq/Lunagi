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

// Go's virtual clock exercises the actual command channel and owner loop.
// A timeout never authorizes a submission: only a new admission can do that.
func TestSingle8LostLogout(t *testing.T) {
	for _, mode := range []string{"portal", "public", "uncertain", "stop-again", "manual"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := &simulated{}
				l.onEnd = func(ctx context.Context) logoutReport {
					<-ctx.Done()
					if ctx.Err() != context.DeadlineExceeded {
						t.Error("cut POST short")
					}
					return logoutReport{ack: unconfirmed, detail: "timeout"}
				}
				l.onOpen = func(ctx context.Context, n int) error {
					if n == 2 {
						if l.closed != 1 || l.ended != 1 {
							t.Error("old link still in use")
						}
						if mode == "uncertain" {
							return errNoPortal
						}
						l.external = mode == "public"
					}
					return nil
				}
				r := run(t, newMemory(), l, true)
				r.send(request{Action: "disconnect"})
				advanceClock(200 * time.Millisecond)
				if mode != "manual" {
					if s := r.send(request{Action: "connect"}); s.State != "finishing" || !s.Desired {
						t.Fatal(s)
					}
					r.send(request{Action: "connect"})
					r.send(request{Action: "check"})
					if mode == "stop-again" {
						r.send(request{Action: "disconnect"})
					}
				}
				advanceClock(299 * time.Millisecond)
				if q := r.state(); !q.Running || (q.Desired && q.State != "finishing") || (!q.Desired && q.State != "idle") {
					t.Fatal("premature cleanup", q)
				}
				advanceClock(time.Millisecond)
				s := r.state()
				logs := strings.Join(s.Logs, "/")
				if !strings.Contains(logs, string(unconfirmed)) || strings.Contains(logs, string(acknowledged)) || l.ended != 1 || l.closed != 1 {
					t.Fatal(s)
				}
				switch mode {
				case "portal":
					if s.State != "online" || l.submits != 2 || len(l.fresh) != 2 || strings.Count(logs, "正在检查网络") != 2 {
						t.Fatal(s, l)
					}
				case "public":
					if s.State != "external" || l.submits != 1 || len(l.fresh) != 2 {
						t.Fatal(s, l)
					}
				case "uncertain":
					if s.State != "waiting" || l.submits != 1 || len(l.fresh) != 2 {
						t.Fatal(s, l)
					}
				default:
					advanceClock(time.Minute)
					if s.State != "idle" || s.Desired || s.Running || len(l.fresh) != 1 || l.submits != 1 {
						t.Fatal(s, l)
					}
				}
				r.close()
			})
		})
	}
}

func TestSingle8QueueBeforeEnd(t *testing.T) {
	for _, drain := range []time.Duration{10 * time.Millisecond, 100 * time.Millisecond} {
		synctest.Test(t, func(t *testing.T) {
			l := &simulated{}
			l.onProbe = func(ctx context.Context, n int) observation {
				if n == 1 {
					<-ctx.Done()
					time.Sleep(drain)
				}
				return observation{online: true}
			}
			l.onEnd = func(ctx context.Context) logoutReport {
				time.Sleep(44 * time.Millisecond)
				if ctx.Err() != nil {
					t.Error("lost reply")
				}
				return logoutReport{ack: acknowledged}
			}
			r := run(t, newMemory(), l, true)
			r.send(request{Action: "disconnect"})
			r.send(request{Action: "connect"})
			// No replacement until BOTH the anonymous reader and authoritative
			// logout POST complete. These independent operations can overlap.
			advanceClock(max(44*time.Millisecond, drain) - time.Millisecond)
			if q := r.state(); q.State != "finishing" || !q.Running {
				t.Fatal(q)
			}
			advanceClock(time.Millisecond)
			s := r.state()
			if s.State != "online" || l.submits != 2 || l.closed != 1 || !strings.Contains(strings.Join(s.Logs, "/"), string(acknowledged)) {
				t.Fatal(s, l)
			}
			r.close()
		})
	}
}

// Exercise the real fixed-origin legacy transport and HTTP response parser
// against loopback. The server withholds headers until the old link is gone.
func TestSingle8LateHTTPReply(t *testing.T) {
	var posts, dials atomic.Int32
	release := make(chan struct{})
	sent := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/warm" {
			w.WriteHeader(204)
			return
		}
		if r.Host != "192.0.2.12:7001" || r.URL.Path != "/term.cgi" || r.Method != "POST" {
			t.Error("wrong origin or request")
		}
		_, _ = io.Copy(io.Discard, r.Body)
		posts.Add(1)
		<-release
		w.Header().Set("Error-Code", "0")
		w.WriteHeader(200)
		close(sent)
	}))
	defer srv.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	const origin = "http://192.0.2.12:7001"
	mode, _ := network.ParseLegacyHTTP(origin)
	hc, err := mode.Client(&http.Transport{DialContext: func(ctx context.Context, n, a string) (net.Conn, error) {
		if a != "192.0.2.12:7001" {
			t.Error("binding or endpoint changed")
		}
		if dials.Add(1) == 2 {
			return nil, context.DeadlineExceeded
		}
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer hc.CloseIdleConnections()
	res, err := hc.Get(origin + "/warm")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	c := &Client{legacy: mode, httpClient: hc, termURL: origin + "/term.cgi?private=redact"}
	c.states = newAttempt()
	c.session.initialize([]byte(fakeFrame()), true)
	c.states.algoID = c.session.GetAlgoID()
	c.states.logged = true
	c.states.ticket = "fake-ticket"
	if result, detail := c.Term(t.Context()); result != notSent || posts.Load() != 0 || !c.states.logged {
		t.Fatal("failed dial must preserve the session", result, detail)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	ack, detail := c.Term(ctx)
	if ack != unconfirmed || posts.Load() != 1 || dials.Load() != 3 || detail != "HTTP=0 Error-Code=- timeout 已连接=true 已写出=true 收到首字节=false" {
		t.Fatal(ack, detail, posts.Load(), dials.Load())
	}
	c.resetSession()
	c.states = newAttempt()
	c.states.logged = true
	c.states.ticket = "new-session"
	close(release)
	select {
	case <-sent:
	case <-time.After(time.Second):
		t.Fatal("missing late reply")
	}
	if !c.states.logged || c.states.ticket != "new-session" || posts.Load() != 1 {
		t.Fatal("late response consumed or replayed")
	}
}

func TestUnsentLogout(t *testing.T) {
	for _, mode := range []string{"retry", "connect", "queued", "expire", "shutdown"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := &simulated{}
				l.onEnd = func(ctx context.Context) logoutReport {
					if l.ended == 1 {
						<-ctx.Done()
						return logoutReport{ack: notSent}
					}
					return logoutReport{ack: acknowledged}
				}
				r := run(t, newMemory(), l, true)
				r.send(request{Action: "disconnect"})
				if mode == "queued" {
					r.send(request{Action: "connect"})
				}
				advanceClock(logoutBudget)
				if mode != "queued" {
					advanceClock(time.Minute)
					if s := r.state(); s.State != "unsent" || s.Desired || l.closed != 0 || len(l.beat) != 0 || l.ended != 1 {
						t.Fatal(s)
					}
				}
				switch mode {
				case "expire":
					advanceClock(4 * time.Minute)
					if s := r.state(); s.Running || l.closed != 1 || l.ended != 1 {
						t.Fatal(s)
					}
					return
				case "shutdown":
					r.close()
					return
				case "connect", "queued":
					r.send(request{Action: "connect"})
					if s := r.state(); s.State != "online" || len(l.beat) != 1 || l.submits != 1 {
						t.Fatal(s)
					}
				}
				r.send(request{Action: "disconnect"})
				if s := r.state(); s.Running || s.Message != string(acknowledged) || l.ended != 2 || l.closed != 1 {
					t.Fatal(s)
				}
			})
		})
	}
}
