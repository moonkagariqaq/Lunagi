package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHeartbeatRecoveryConfirmsFailureAndResetsOnSuccess(t *testing.T) {
	start := time.Unix(0, 0)
	failed := errors.New("simulated heartbeat timeout")
	c := Client{keepRetry: "45"}
	if c.recordHeartbeat(start, failed) || !c.nextHeartbeat.Equal(start.Add(15*time.Second)) {
		t.Fatal("first failure must schedule a confirmation, not a reconnect")
	}
	next := c.nextHeartbeat
	if c.recordHeartbeat(next, nil) || c.heartbeatFailures != 0 || !c.nextHeartbeat.Equal(next.Add(45*time.Second)) {
		t.Fatal("recovery must reset the counter and restore the server interval")
	}
	if c.recordHeartbeat(c.nextHeartbeat, failed) {
		t.Fatal("a failure after recovery must not count as a second failure")
	}
	if !c.recordHeartbeat(c.nextHeartbeat, failed) {
		t.Fatal("second consecutive failure must request a fresh core")
	}
}

func TestInvalidInitialHeartbeatIntervalStillSchedulesHeartbeat(t *testing.T) {
	for _, value := range []string{"", "abc", "0", "-1", "99999999999999999999", "3601", " 45 "} {
		now := time.Unix(0, 0)
		c := Client{keepRetry: value}
		c.recordHeartbeat(now, nil)
		want := 180 * time.Second
		if value == " 45 " {
			want = 45 * time.Second
		}
		if c.nextHeartbeat.Sub(now) != want {
			t.Errorf("%q: got %s, want %s", value, c.nextHeartbeat.Sub(now), want)
		}
	}
}

func TestConfirmedHeartbeatFailureLeavesSessionForNormalLogout(t *testing.T) {
	var termRequests atomic.Int32
	var heartbeats atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/keep", func(w http.ResponseWriter, r *http.Request) {
		heartbeats.Add(1)
		fmt.Fprint(w, "<response><response-code>200</response-code></response>")
	})
	mux.HandleFunc("/term", func(w http.ResponseWriter, r *http.Request) {
		termRequests.Add(1)
		fmt.Fprint(w, "<response><response-code>0</response-code></response>")
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	states := NewStates()
	states.RefreshStates()
	states.SetLogged(true)
	states.SetTicket("mock-ticket")
	session := NewSession()
	session.cipher = plainTestCipher{}
	session.initialized = true
	client := NewClient(Options{}, states, session)
	client.keepURL, client.termURL = server.URL+"/keep", server.URL+"/term"
	client.heartbeatFailures = 1 // first failure already observed
	client.Run()
	if !states.IsLogged() || !session.IsInitialized() || states.GetTicket() != "mock-ticket" {
		t.Fatal("the old session must remain available for main's standard logout")
	}
	client.Term()
	if heartbeats.Load() != 1 || termRequests.Load() != 1 {
		t.Fatalf("expected one confirmation and one logout; got %d, %d", heartbeats.Load(), termRequests.Load())
	}
}

func TestLongPauseInterruptible(t *testing.T) {
	for _, stop := range []bool{false, true} {
		states := NewStates()
		states.SetLogged(true)
		done, cancel := make(chan struct{}), make(chan struct{})
		c := &Client{states: states, stop: cancel, wake: make(chan struct{}, 1), nextHeartbeat: time.Now().Add(time.Hour)}
		go func() { c.pause(time.Hour); close(done) }()
		if stop {
			close(cancel)
		} else {
			c.wake <- struct{}{}
		}
		select {
		case <-done:
			if c.nextHeartbeat.IsZero() == stop {
				t.Fatal("wrong wake behavior")
			}
		case <-time.After(time.Second):
			t.Fatal("cannot interrupt timer")
		}
	}
}

func TestExtendedHeartbeatSchedule(t *testing.T) {
	c := Client{keepRetry: "180"}
	now := time.Unix(0, 0)
	for i := 0; i < 43200; i++ {
		if i%79 == 0 {
			if c.recordHeartbeat(now, errors.New("temporary")) {
				t.Fatal("isolated timeout restarted")
			}
			now = c.nextHeartbeat
		}
		if c.recordHeartbeat(now, nil) || c.nextHeartbeat.Sub(now) != 180*time.Second {
			t.Fatal("schedule drift")
		}
		now = c.nextHeartbeat
	}
}

func TestLoopProgressDoesNotAdvanceServerDeadline(t *testing.T) {
	s := NewStates()
	s.SetLogged(true)
	end := time.Now().Add(180 * time.Second)
	c := Client{states: s, nextHeartbeat: end}
	c.pause(6300 * time.Millisecond)
	if c.progressID != 3 || !c.nextHeartbeat.Equal(end) {
		t.Fatal("expected idle, idle, busy without network wake")
	}
}
