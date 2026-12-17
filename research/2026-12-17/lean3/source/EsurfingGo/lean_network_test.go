package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"testing"

	"esurfing/network"
)

// Both anonymous targets may share sockets by authority. A third destination,
// plaintext, a Host rewrite or a redirect must not escape the two-origin fence.
func TestLeanSharedEgressFence(t *testing.T) {
	var calls atomic.Int32
	stop := errors.New("fake dial")
	tr := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { calls.Add(1); return nil, stop }}
	c, err := trustedClientFor(tr, trustedOrigin(network.PrimaryHost+":443"), trustedOrigin(network.BackupHost+":443"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseIdleConnections()
	for _, tc := range []struct {
		url, host string
		allow     bool
	}{
		{mainExit, "", true}, {secondExit, "", true}, {"https://other.invalid/generate_204", "", false},
		{"http://" + network.BackupHost + "/generate_204", "", false}, {mainExit, "other.invalid", false},
	} {
		before := calls.Load()
		req, err := http.NewRequestWithContext(t.Context(), "GET", tc.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.host != "" {
			req.Host = tc.host
		}
		_, err = c.Do(req)
		if err == nil || errors.Is(err, stop) != tc.allow || (calls.Load() > before) != tc.allow {
			t.Fatal(tc, err, calls.Load()-before)
		}
		if c.CheckRedirect(req, []*http.Request{req}) != http.ErrUseLastResponse {
			t.Fatal("followed redirect")
		}
	}
}
