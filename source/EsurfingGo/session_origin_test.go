package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSessionOriginTargets(t *testing.T) {
	const login = "https://auth.example/login"
	const keep = "https://AUTH.example:443/keep?mode=fixture"
	const term = "https://auth.example/term"
	for _, target := range []string{
		"https://elsewhere.example/keep", "https://auth.example:444/keep",
		"http://auth.example/keep", "https://demo@auth.example/keep",
		"/keep", "//auth.example/keep", "https:keep", "https://auth.example:0/keep",
		"https://auth.example:/keep", "https://auth.example/keep#",
	} {
		for _, invalid := range [][2]string{{target, term}, {keep, target}} {
			c := &Client{}
			if err := c.bindSessionTargets(login, invalid[0], invalid[1]); !errors.Is(err, errSessionTarget) {
				t.Fatalf("invalid destination was accepted: %q", target)
			}
			if c.loginURL != "" || c.keepURL != "" || c.termURL != "" {
				t.Fatal("invalid reply partially changed session state")
			}
			if _, err := c.heartbeatTarget(); !errors.Is(err, errSessionTarget) {
				t.Fatal("heartbeat destination exists without a login")
			}
		}
	}
	c := &Client{}
	if err := c.bindSessionTargets(login, keep, term); err != nil {
		t.Fatal(err)
	}
	if got, err := c.heartbeatTarget(); err != nil || got != keep || c.termURL != term {
		t.Fatal("valid same-origin paths/queries were changed")
	}
}

func TestSessionOriginOptionalTargets(t *testing.T) {
	const login = "https://auth.example/login"
	c := &Client{states: &States{}}
	if err := c.bindSessionTargets(login, "", ""); err != nil {
		t.Fatal(err)
	}
	c.states.SetAuthURL("https://unrelated.example/login")
	if got, err := c.heartbeatTarget(); err != nil || got != login || c.keepURL != "" || c.termURL != "" {
		t.Fatal("fallback moved with mutable discovery state or optional fields changed")
	}
}

// Requests are passed to an in-memory substitute; no sockets or credentials.
type fixtureSessionTransport func(*http.Request) (*http.Response, error)

func (f fixtureSessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSessionOriginRejectsBeforeFollowup(t *testing.T) {
	const login = "https://auth.example/login"
	for _, fixture := range []string{
		"<keep-url>https://other.example/keep</keep-url><term-url>https://auth.example/term</term-url>",
		"<keep-url>https://auth.example/keep</keep-url><term-url>https://other.example/term</term-url>",
	} {
		requests := 0
		states := NewStates()
		states.SetAuthURL(login)
		session := NewSession()
		session.cipher = plainTestCipher{}
		session.initialized = true
		transport := fixtureSessionTransport(func(req *http.Request) (*http.Response, error) {
			requests++
			if req.URL.String() != login || requests != 1 {
				t.Fatal("a follow-up call reached the transport")
			}
			body := "<response><response-code>0</response-code>" + fixture + "</response>"
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
		})
		c := NewClient(Options{}, states, session, transport)
		if err := c.login(""); !errors.Is(err, errSessionTarget) {
			t.Fatal("login reply widened session destination")
		}
		if err := c.heartbeat("fixture"); !errors.Is(err, errSessionTarget) {
			t.Fatal("heartbeat did not stop after invalid login reply")
		}
		c.Term()
		if requests != 1 {
			t.Fatal("unexpected count for the in-memory login")
		}
	}
}
