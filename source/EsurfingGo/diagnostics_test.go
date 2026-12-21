package main

import (
	"context"
	"errors"
	"net"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func readDiag(t *testing.T, d *diagnostic) string {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(d.dir, "detail-service.log"))
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestDiagCableEvidence(t *testing.T) {
	d := newDiagnostic(t.TempDir())
	a := time.Date(2026, 12, 1, 12, 34, 0, 123456000, time.UTC)
	d.media(5, 1, a)
	d.public(5, a, a.Add(time.Second))
	d.media(5, 2, a.Add(time.Second))
	up := a.Add(5 * time.Second)
	d.media(5, 1, up)
	d.public(6, up, up.Add(time.Second))
	d.public(5, up.Add(-time.Millisecond), up.Add(time.Minute))
	if strings.Contains(readDiag(t, d), "ms=") {
		t.Fatal("baseline, unrelated or pre-link request counted")
	}
	d.public(5, up, up.Add(5432*time.Millisecond))
	d.public(5, up, up.Add(time.Minute))
	s := readDiag(t, d)
	if strings.Count(s, "ms=") != 1 || !strings.Contains(s, "ms=5432") || !strings.Contains(s, "12:34:00.123") {
		t.Fatal(s)
	}
	d.media(5, 2, up.Add(time.Minute))
	d.media(5, 1, up.Add(time.Minute*2))
	d.media(5, 0, up.Add(time.Minute*3))
	d.public(5, up.Add(time.Minute*4), up.Add(time.Minute*4))
	if strings.Count(readDiag(t, d), "ms=") != 1 {
		t.Fatal("unknown transition inherited")
	}
}
func TestDiagDNSAndCommandPrivacy(t *testing.T) {
	d := newDiagnostic(t.TempDir())
	old := observer.Swap(d)
	defer observer.Store(old)
	const addr = "192.0.2.115"
	if d.address(addr) == addr || d.address(addr) != d.address(addr) || newDiagnostic(t.TempDir()).address(addr) == d.address(addr) || d.address("password:don't log") != "none" {
		t.Fatal("alias")
	}
	c := dnsTrace(context.Background(), 4)
	trace := httptrace.ContextClientTrace(c)
	trace.DNSDone(httptrace.DNSDoneInfo{Err: errors.New("secret-url-ticket")})
	trace.DNSDone(httptrace.DNSDoneInfo{Addrs: []net.IPAddr{{IP: net.ParseIP(addr)}}})
	trace.DNSDone(httptrace.DNSDoneInfo{Addrs: []net.IPAddr{{IP: net.ParseIP(addr)}}})
	r := request{Action: "connect", Trace: 27, Token: "secret-key", Settings: &settings{Password: "secret-password", User: "secret-account"}}
	traceEvent(r, "actor_begin", time.Now(), 13)
	r.Action = "secret-other"
	traceEvent(r, "phase", time.Now(), 10)
	d.event(time.Now(), "bad\r\nsecret")
	s := readDiag(t, d)
	if strings.Contains(s, "secret") || strings.Contains(s, addr) || strings.Count(s, "if=4 resolved") != 1 || !strings.Contains(s, "trace=27 phase=actor_begin elapsed_ms=13") {
		t.Fatal(s)
	}
}
func TestDiagSizeBoundAndRace(t *testing.T) {
	d := newDiagnostic(t.TempDir())
	base := filepath.Join(d.dir, "detail-service.log")
	var wg sync.WaitGroup
	for j := 0; j < 5; j++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				d.event(time.Now(), strings.Repeat("a", 435))
			}
		}()
	}
	wg.Wait()
	entries, _ := os.ReadDir(d.dir)
	if len(entries) != 2 {
		t.Fatal(len(entries))
	}
	for _, f := range []string{base, base + ".1"} {
		st, e := os.Stat(f)
		if e != nil || st.Size() > diagnosticLimit {
			t.Fatal(st, e)
		}
	}
}
