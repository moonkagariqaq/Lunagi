package network

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestSingle10DiscoveryFailures(t *testing.T) {
	entry, _ := url.Parse(signIn)
	for _, tc := range []struct {
		name  string
		err   error
		label string
	}{
		{"dns", &net.OpError{Op: "dial", Err: &net.DNSError{Name: "DO_NOT_LOG", Err: "DO_NOT_LOG"}}, "DNS失败"},
		{"dial", &net.OpError{Op: "dial", Err: errors.New("DO_NOT_LOG")}, "建连失败"},
		{"dial-timeout", &net.OpError{Op: "dial", Err: context.DeadlineExceeded}, "建连超时"},
		{"ordinary", errors.New("DO_NOT_LOG"), "传输失败"},
		{"timeout", nil, "超时"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, partial := range []bool{false, true} {
				synctest.Test(t, func(t *testing.T) {
					start := time.Now()
					got := PortalQuery(t.Context(), portalProbe(func(r *http.Request) (*http.Response, error) {
						if partial && r.URL.String() == monitorTargets[0] {
							return &http.Response{StatusCode: 302, Body: http.NoBody, Header: http.Header{"Location": {"https://DO_NOT_LOG.invalid/landing?" + ac + user}}}, nil
						}
						if tc.err == nil {
							<-r.Context().Done()
							return nil, r.Context().Err()
						}
						return nil, tc.err
					}), entry)
					want := "无响应"
					if partial {
						want = "展示页缺少佐证"
					}
					if got.Public || got.Query != "" || !strings.Contains(got.Detail, want) || !strings.Contains(got.Detail, tc.label) || strings.Contains(got.Detail, "DO_NOT_LOG") || strings.Contains(got.Detail, "192.") {
						t.Fatal(got)
					}
					if tc.err == nil && time.Since(start) != 4*time.Second {
						t.Fatal(time.Since(start))
					}
				})
			}
		})
	}
}

func TestDiscoveryDeadlinePhase(t *testing.T) {
	for i, want := range []string{"超时", "解析超时", "建连超时", "写入阶段超时", "等响应超时"} {
		h := probeHTTP(t.Context(), portalProbe(func(r *http.Request) (*http.Response, error) {
			tr := httptrace.ContextClientTrace(r.Context())
			if i >= 1 {
				tr.DNSStart(httptrace.DNSStartInfo{})
			}
			if i >= 2 {
				tr.ConnectStart("tcp4", "")
			}
			if i >= 3 {
				tr.GotConn(httptrace.GotConnInfo{})
			}
			if i >= 4 {
				tr.WroteRequest(httptrace.WroteRequestInfo{})
			}
			return nil, context.DeadlineExceeded
		}), monitorTargets[0])
		if h.failure != want || h.public || h.ac != "" {
			t.Fatal(i, h)
		}
	}
}
