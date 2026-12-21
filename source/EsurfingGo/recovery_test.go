package main

import (
	"context"
	"testing"
	"time"
)

func TestRecoveryEvidence(t *testing.T) {
	var last time.Time
	n := 0
	for _, c := range []struct {
		second int
		portal bool
		want   int
	}{{1, false, 0}, {5, true, 1}, {8, true, 1}, {9, true, 2}, {15, false, 0}, {25, true, 1}, {90, true, 1}, {101, true, 2}} {
		last, n = nextRedirects(last, c.portal, time.Unix(int64(c.second), 0))
		if n != c.want {
			t.Fatal(c, n)
		}
	}
}

func TestExitRecovery(t *testing.T) {
	yes := func(context.Context) bool { return true }
	no := func(context.Context) bool { return false }
	for _, c := range []struct {
		a, b, p        exitCheck
		online, portal bool
	}{{yes, no, yes, true, false}, {no, yes, yes, true, false}, {no, no, no, false, false}, {no, no, yes, false, true}} {
		for _, retry := range []bool{false, true} {
			a, b := probeExit(context.Background(), retry, c.a, c.b, c.p)
			if a != c.online || b != c.portal {
				t.Fatal(a, b)
			}
		}
	}
	if exitDelay(1, 0, 3*time.Second) != time.Second || exitDelay(2, 1, 3*time.Second) != 4*time.Second || exitDelay(37, 0, 3*time.Second) != 12*time.Second {
		t.Fatal("cadence")
	}
}

func TestExitWithoutPortal(t *testing.T) {
	yes := func(context.Context) bool { return true }
	no := func(context.Context) bool { return false }
	for _, f := range []exitCheck{yes, no} {
		ok, p := probeExit(context.Background(), true, no, f, nil)
		if ok != f(context.Background()) || p {
			t.Fatal(ok, p)
		}
	}
}

func TestFourYearSchedule(t *testing.T) {
	// Virtual time: repeated outage, portal and healthy periods, no network traffic.
	now := time.Unix(1797379200, 0)
	end := now.AddDate(4, 0, 0)
	var last time.Time
	failures, redirects, rounds := 0, 0, 0
	for now.Before(end) {
		phase := rounds % 1000
		if phase < 100 {
			failures++
		} else {
			failures = 0
		}
		portal := phase == 98 || phase == 99
		last, redirects = nextRedirects(last, portal, now)
		if (redirects == 2) != (phase == 99) {
			t.Fatal(rounds, redirects)
		}
		delay := exitDelay(failures, redirects, 3*time.Second)
		if delay < time.Second || delay > 12*time.Second {
			t.Fatal(delay)
		}
		now = now.Add(delay + 3*time.Second)
		rounds++
	}
	t.Logf("%d virtual rounds", rounds)
}
