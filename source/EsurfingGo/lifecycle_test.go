package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var escaped string

func BenchmarkEscape(b *testing.B) {
	for _, s := range []string{"fixture123", "a<&>\"'b"} {
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				escaped = xmlEscape(s)
			}
		})
	}
}
func TestEscaping(t *testing.T) {
	if xmlEscape("a<&>\"'b") != "a&lt;&amp;&gt;&quot;&apos;b" {
		t.Fatal("escaping")
	}
	if strings.Contains(xmlEscape("&lt;"), "<") {
		t.Fatal("unsafe")
	}
}
func TestClientCredentialLifetime(t *testing.T) {
	typ := reflect.TypeOf(Client{})
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Type == reflect.TypeOf(Options{}) {
			t.Fatal("credentials retained on client")
		}
	}
}

func TestResetSession(t *testing.T) {
	c := Client{inferred: true, keepURL: "stale", termURL: "stale", keepRetry: 45}
	c.states.logged = true
	c.states.ticket = "fixture"
	c.states.AuthURL = "old"
	c.states.UserIP = "192.0.2.2"
	c.resetSession()
	c.resetSession()
	if c.states.logged || c.states.ticket != "" || c.states.AuthURL != "" || c.states.UserIP != "" || c.inferred || c.keepURL != "" || c.termURL != "" || c.keepRetry != 0 {
		t.Fatal("stale session")
	}

}

func TestHeartbeatInterval(t *testing.T) {
	for raw, want := range map[string]time.Duration{"": 0, "-1": 0, "0": 0, "1": time.Second, "3600": time.Hour, "3601": 0, "bad": 0} {
		if heartbeatInterval(raw) != want {
			t.Fatal(raw)
		}
	}
}
