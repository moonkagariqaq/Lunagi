package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExistingSession(t *testing.T) {
	for _, code := range []int{204, 200, 302, 403} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		o, _ := configuredOrigin(srv.URL)
		c, e := newTrustedHTTPClient(o, srv.Client().Transport.(*http.Transport))
		if e != nil {
			t.Fatal(e)
		}
		if checkOnline(context.Background(), c, srv.URL, func() bool { return true }) != (code == 204) {
			t.Fatal(code)
		}
		n := 0
		if checkOnline(context.Background(), c, srv.URL, func() bool { n++; return n == 1 }) {
			t.Fatal("changed adapter")
		}
		c.CloseIdleConnections()
		srv.Close()
	}
}
