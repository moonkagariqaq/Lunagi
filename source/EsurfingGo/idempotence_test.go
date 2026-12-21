package main

import (
	"testing"
	"testing/synctest"
)

func TestDurableStopIsIdempotent(t *testing.T) {
	for _, retryWrite := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			m, l := newMemory(), &simulated{}
			r := run(t, m, l, true)
			m.fail = retryWrite
			ack := r.send(request{Action: "disconnect", Trace: 31})
			if (ack.Error != "") != retryWrite {
				t.Fatal(ack.Error)
			}
			stopped := r.state()
			if stopped.Desired || stopped.Running || stopped.Message != string(acknowledged) || l.ended != 1 {
				t.Fatal(stopped)
			}
			m.fail = !retryWrite // a repeated durable stop must not attempt a write
			ack = r.send(request{Action: "disconnect", Trace: 32})
			if ack.Error != "" || !m.p.ManualStop || l.ended != 1 || l.submits != 1 {
				t.Fatal(ack.Error, m.p.ManualStop, l.ended, l.submits)
			}
			if !retryWrite && (r.state().Message != stopped.Message || r.state().LogToken != stopped.LogToken) {
				t.Fatal("duplicate stop erased the session acknowledgement")
			}
		})
	}
}

// Re-saving the same remembered profile must not turn a short wire loss into
// another ticket and password submission. A real account/route change still
// rotates the revision (the earlier credential-retirement tests cover that).
func TestUnchangedSavePreservesLease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, l := newMemory(), dropFixture()
		r := run(t, m, l, true)
		before := r.state()
		same := m.p.settings
		saved := r.send(request{Action: "save", Settings: &same})
		r.send(request{Action: "check"})
		l.onBinding = nil
		r.send(request{Action: "check"})
		after := r.state()
		t.Logf("same-profile save + cable bounce: opens=%d logins=%d closes=%d heartbeats=%d old=%s saved=%s", len(l.fresh), l.submits, l.closed, len(l.beat), before.AccountVersion, saved.AccountVersion)
		if saved.Error != "" || saved.AccountVersion != before.AccountVersion || after.Since != before.Since || after.State != "online" || l.submits != 1 || len(l.fresh) != 1 || len(l.beat) != 1 {
			t.Fatal("unnecessary reacquisition")
		}
		m.fail = true
		if s := r.send(request{Action: "save", Settings: &same}); s.Error != "" {
			t.Fatal("unchanged durable profile rewritten")
		}
	})
}

func TestExplicitConnectRechecksExternal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, l := newMemory(), &simulated{external: true}
		r := run(t, m, l, true)
		if s := r.state(); s.State != "external" || l.probes != 0 {
			t.Fatal("expected external connection", s.State, l.probes)
		}
		m.fail = true // checking must not rewrite the durable profile
		if s := r.send(request{Action: "connect"}); s.Error != "" {
			t.Fatal(s.Error)
		}
		if s := r.state(); s.State != "external" || l.probes != 1 || l.submits != 0 || l.ended != 0 {
			t.Fatal("explicit connect did not safely recheck external connectivity", s.State, l.probes, l.submits, l.ended)
		}
	})
}
