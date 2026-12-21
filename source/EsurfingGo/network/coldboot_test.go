package network

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
)

func TestColdDNSProvenance(t *testing.T) {
	for _, tc := range []struct {
		second      string
		dns, public bool
	}{
		{"dns", true, false}, {"resolve", true, false}, {"tcp", false, false}, {"http", false, false}, {"public", false, true},
	} {
		t.Run(tc.second, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ep, _ := url.Parse(signIn)
				out := PortalQuery(t.Context(), portalProbe(func(r *http.Request) (*http.Response, error) {
					if r.URL.Host == PrimaryHost || tc.second == "dns" {
						return nil, &net.DNSError{Err: "fixture"}
					}
					tr := httptrace.ContextClientTrace(r.Context())
					if tc.second == "resolve" {
						tr.DNSStart(httptrace.DNSStartInfo{})
						return nil, context.DeadlineExceeded
					}
					if tc.second == "tcp" {
						tr.ConnectStart("tcp", "fixture")
						return nil, context.DeadlineExceeded
					}
					code := 200
					if tc.second == "public" {
						code = 204
					}
					return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
				}), ep)
				if out.DNSUnavailable != tc.dns || out.Public != tc.public || out.Query != "" {
					t.Fatal(out)
				}
			})
		})
	}
}
