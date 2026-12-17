package main

import (
	"testing"
	"testing/synctest"
)

// Automatic selects the SCM boot policy, not the identity of an acquired
// campus session. It must not revive a lease invalidated by an intervening save.
func TestBootPolicyIsNotSessionIdentity(t *testing.T) {
	for _, mode := range []string{"boot_only", "previous_credential_edit", "failed_persist"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, l := newMemory(), dropFixture()
				r := run(t, m, l, true)
				if mode == "previous_credential_edit" {
					changed := m.p.settings
					changed.User = "mock_b"
					if s := r.send(request{Action: "save", Settings: &changed}); s.Error != "" {
						t.Fatal(s)
					}
				}
				p := m.p.settings
				p.Automatic = !p.Automatic
				m.fail = mode == "failed_persist"
				saved := r.send(request{Action: "save", Settings: &p})
				if (saved.Error != "") != m.fail || (saved.AccountVersion == p.AccountVersion) != m.fail {
					t.Fatal("wrong save outcome/revision", saved, m.fail)
				}
				m.fail = false
				r.send(request{Action: "check"})
				l.onBinding = nil
				r.send(request{Action: "check"})
				t.Logf("opens=%d submits=%d closes=%d recovered=%d", len(l.fresh), l.submits, l.closed, len(l.beat))
				if mode == "previous_credential_edit" {
					if l.submits != 2 || l.admitted[1] != "mock_b" || len(l.beat) != 0 {
						t.Fatal("past lease revived", l.admitted, l.beat)
					}
				} else if l.submits != 1 || len(l.beat) != 1 || l.closed != 0 {
					t.Fatal("wrongly retired")
				}
			})
		})
	}
}
