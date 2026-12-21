package main

import (
	"context"
	"esurfing/network"
	"time"
)

// Absence of a portal during a WAN outage must not restore the healthy cadence.
const confirmationGap = 4 * time.Second

func exitDelay(failures, redirects int, elapsed time.Duration) time.Duration {
	switch {
	case redirects > 0:
		return confirmationGap
	case failures > 0 && failures <= 36:
		// Count time spent probing toward the next round. Never overlap rounds.
		return max(time.Second, 4*time.Second-elapsed)
	default:
		return 12 * time.Second
	}
}

type exitCheck func(context.Context) bool

func probeExit(parent context.Context, recheck bool, primary, secondary, portal exitCheck) (bool, bool) {
	return probeWithDelay(parent, recheck, primary, secondary, portal, 1500*time.Millisecond)
}

// Delay the backup only while the primary is pending. A failure starts it immediately.
func probeWithDelay(parent context.Context, recheck bool, primary, secondary, portal exitCheck, grace time.Duration) (bool, bool) {
	budget := 4 * time.Second
	if portal == nil {
		budget = 5 * time.Second
	} else if recheck {
		budget = 3 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	checks := []exitCheck{primary, secondary}
	if portal != nil {
		checks = append(checks, portal)
	}
	if recheck {
		grace = 0
	}
	var online, captive bool
	network.Hedge(ctx, grace, len(checks), func(i int) bool {
		return checks[i](ctx)
	}, func(i int, ok bool) bool {
		if i == 2 {
			captive = ok
		} else {
			online = ok
		}
		return online
	})
	return online && parent.Err() == nil, !online && captive && parent.Err() == nil

}

const observationMaxAge = 5 * time.Second
