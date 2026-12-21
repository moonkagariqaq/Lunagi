package main

import (
	"context"
	"errors"
	"esurfing/network"
	"net/http"
	"time"
)

func failure(stage, result string, err error) error {
	var detail *network.AuthResponseError
	if stage == "login" && errors.As(err, &detail) {
		return detail
	}
	return errors.New(stage + "/" + result)
}

// A valid prior witness within the confirmation window is enough; there is
// never a third witness because the second one immediately retires the lease.
func nextRedirects(last time.Time, ok bool, now time.Time) (time.Time, int) {
	if !ok {
		return time.Time{}, 0
	}
	if gap := now.Sub(last); !last.IsZero() && gap < confirmationGap {
		return last, 1
	} else if !last.IsZero() && gap <= time.Minute {
		return now, 2
	}
	return now, 1
}

func isCancelledHeartbeat(err error) bool {
	var d *network.AuthResponseError
	return errors.As(err, &d) && d.BusinessCode == nil && d.Reason == "cancelled"
}
func transientHeartbeat(err error) bool {
	var d *network.AuthResponseError
	return errors.As(err, &d) && d.BusinessCode == nil && (d.Reason == "timeout" || d.Reason == "connection_closed" || d.Reason == "transport_failed")
}
func waitOnline(ctx context.Context, online, valid func() bool) bool {
	for _, delay := range []time.Duration{0, time.Second, 2 * time.Second} {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(delay):
		}
		if !valid() {
			return false
		}
		if online() {
			return true
		}
	}
	return false
}

func checkOnline(ctx context.Context, hc *http.Client, raw string, valid func() bool) bool {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if e != nil || !valid() {
		return false
	}
	resp, e := hc.Do(req)
	if e != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 204 && valid()
}
