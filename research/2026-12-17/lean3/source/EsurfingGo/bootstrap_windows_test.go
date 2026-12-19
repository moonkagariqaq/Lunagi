package main

import (
	"path/filepath"
	"testing"
)

func TestServiceFirstRun(t *testing.T) {
	dir := t.TempDir()
	d := &disk{owner: "test-owner", path: filepath.Join(dir, "settings.dat"), history: dir}
	p := profile{settings: settings{
		OwnerSid: d.owner, AccountVersion: "initial",
		route: route{Portal: "http://121.8.177.212:7001/index.cgi"},
	}}
	if err := d.write(p); err != nil {
		t.Fatal(err)
	}
	e, err := newEngine(d, nil, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if e.snap.Desired || !e.wake.IsZero() {
		t.Fatal("empty profile requested login")
	}
	s := p.settings
	s.User, s.Password, s.Remember, s.Automatic = "fixture", "test-only", true, true
	if msg := e.command(request{Action: "save", Settings: &s}); msg != "" {
		t.Fatal(msg)
	}
	e, err = newEngine(d, nil, true, true)
	if err != nil || !e.snap.Desired || e.wake.IsZero() {
		t.Fatal("saved profile did not schedule boot login", err)
	}
}
