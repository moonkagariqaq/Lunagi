package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Observation only. No timer, probe, owner of a session or authentication input.
var observer atomic.Pointer[diagnostic]

const diagnosticLimit = 256 << 10
const displayTime = "2006-01-02 15:04:05.000"

type cable struct {
	state uint32
	up    time.Time
}
type diagnostic struct {
	mu    sync.Mutex
	dir   string
	key   [32]byte
	last  map[string]string
	links map[int]cable
}

func newDiagnostic(dir string) *diagnostic {
	d := &diagnostic{dir: dir, last: make(map[string]string), links: make(map[int]cable)}
	rand.Read(d.key[:])
	return d
}
func (d *diagnostic) address(s string) string {
	if net.ParseIP(s) == nil {
		return "none"
	}
	h := hmac.New(sha256.New, d.key[:])
	h.Write([]byte(s))
	return fmt.Sprintf("%x", h.Sum(nil)[:6])
}
func (d *diagnostic) append(at time.Time, msg string) {
	if len(msg) > 480 || strings.ContainsAny(msg, "\r\n") {
		return
	}
	name := filepath.Join(d.dir, "detail-service.log")
	line := at.Format(displayTime) + " service " + msg + "\r\n"
	if st, e := os.Stat(name); e == nil && st.Size()+int64(len(line)) > diagnosticLimit {
		prev := name + ".1"
		_ = os.Remove(prev)
		if os.Rename(name, prev) != nil {
			return
		}
	}
	f, e := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if e == nil {
		_, _ = f.WriteString(line)
		_ = f.Close()
	}
}
func (d *diagnostic) event(at time.Time, msg string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.append(at, msg)
}
func diagnosticEvent(msg string) {
	if d := observer.Load(); d != nil {
		d.event(time.Now(), msg)
	}
}
func (d *diagnostic) change(key, value string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.last[key] == value {
		return
	}
	if len(d.last) >= 256 {
		clear(d.last)
	}
	d.last[key] = value
	d.append(time.Now(), key+" "+value)
}
func (d *diagnostic) media(idx int, state uint32, at time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	old, known := d.links[idx]
	if known && old.state == state {
		return
	}
	if len(d.links) >= 64 && !known {
		clear(d.links)
		known = false
	}
	entry := cable{state: state}
	if state == 2 {
		delete(d.last, fmt.Sprintf("existing_dns_observation if=%d", idx))
		delete(d.last, fmt.Sprintf("adapter_eligible if=%d", idx))
		delete(d.last, fmt.Sprintf("egress_observation if=%d", idx))
	}
	if known && old.state == 2 && state == 1 {
		entry.up = at
	}
	d.links[idx] = entry
	d.append(at, fmt.Sprintf("local_media_snapshot if=%d previous=%d state=%d observed_transition=%t", idx, old.state, state, known))
}
func (d *diagnostic) public(idx int, started, observed time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.links[idx]
	if c.up.IsZero() || started.Before(c.up) || observed.Before(started) {
		return
	}
	d.append(observed, fmt.Sprintf("local_media_up_observed_to_public_observed if=%d ms=%d", idx, observed.Sub(c.up).Milliseconds()))
	c.up = time.Time{}
	d.links[idx] = c
}
func publicObserved(idx int, start, t time.Time) {
	if d := observer.Load(); d != nil {
		d.public(idx, start, t)
	}
}
func dnsTrace(ctx context.Context, idx int) context.Context {
	d := observer.Load()
	if d == nil {
		return ctx
	}
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{DNSDone: func(v httptrace.DNSDoneInfo) {
		result := "unresolved"
		if v.Err == nil && len(v.Addrs) > 0 {
			result = "resolved"
		}
		d.change(fmt.Sprintf("existing_dns_observation if=%d", idx), result)
	}})
}
func traceEvent(req request, event string, at time.Time, ms int64) {
	if (req.Action != "connect" && req.Action != "disconnect") || req.Trace <= 0 {
		return
	}
	if d := observer.Load(); d != nil {
		d.event(at, fmt.Sprintf("command=%s trace=%d phase=%s elapsed_ms=%d", req.Action, req.Trace, event, ms))
	}
}
