package network

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type portalProbe func(*http.Request) (*http.Response, error)

func (p portalProbe) RoundTrip(r *http.Request) (*http.Response, error) { return p(r) }

const signIn = "http://192.0.2.12:7001/index.cgi"
const ac = "wlanacip=192.0.2.1"
const user = "&wlanuserip=192.0.2.2"
const redirect = signIn + "?" + ac + user

func TestSingle6Portal(t *testing.T) {
	entry, _ := url.Parse(signIn)
	for _, s := range []struct {
		name, a, b, query string
		online            bool
	}{
		{"public", "204", "204", "", true},
		{"portal", redirect, redirect + "&token=discard", ac + user, false},
		{"late-public", redirect, "late-204", "", true},
		{"early-public", "204", redirect, "", true},
		{"public-stalled", "timeout", "204", "", true},
		{"partial", redirect, "timeout", ac + user, false},
		{"backup-only", "failure", redirect, ac + user, false},
		{"primary-only", redirect, "failure", ac + user, false},
		{"ac-unavailable", signIn + "?" + ac, "failure", ac, false},
		{"ac-mixed-reverse", signIn + "?" + ac, redirect, ac + user, false},
		{"ac-elsewhere", signIn + "?wlanacip=192.0.2.3", redirect, "", false},
		{"broken-url", "http://[bad", redirect, "", false},
		{"mismatched-alone", "failure", "http://example.org/landing?" + ac + user, "", false},
		{"mismatched-ac", "http://example.org/landing?" + ac, "http://example.org/landing?" + ac, "", false},
		{"same-alias", "https://portal.example.org/landing?" + ac + user, "https://portal.example.org/landing?" + ac + user + "&unused=secret", ac + user, false},
		{"different-alias", "https://portal.example.org/landing?" + ac + user, "https://portal2.example.org/landing?" + ac + user, "", false},
		{"alias-conflict", "https://portal.example.org/landing?" + ac + user, "https://portal.example.org/landing?" + ac + user + "1", "", false},
		{"cancel-partial", redirect, "timeout", "", false},
		{"both-stalled", "timeout", "timeout", "", false},
		{"unknown-page", "200", redirect, "", false},
		{"ac-only", signIn + "?" + ac, signIn + "?" + ac, ac, false},
		{"missing-ip", redirect, signIn + "?" + ac, ac + user, false},
		{"conflicting-ip", redirect, redirect + "1", "", false},
		{"foreign", redirect, "http://192.0.2.13:7001/index.cgi?" + ac + user, "", false},
		{"spoof", "http://192.0.2.12:7001@other.invalid/?" + ac + user, redirect, "", false},
		{"other-path", signIn + "2?" + ac + user, redirect, "", false},
		{"extra-location", "duplicate", redirect, "", false},
		{"fragment", redirect + "#x", redirect, "", false},
		{"duplicate-user", redirect + user, redirect + user, "", false},
		{"duplicate-ac", redirect + "&" + ac, redirect, "", false},
		{"loopback", signIn + "?wlanacip=127.0.0.1" + user, redirect, "", false},
		{"malformed", signIn + "?" + ac + "&wlanuserip=bad", signIn + "?" + ac + "&wlanuserip=bad", "", false},
		{"no-query", signIn, signIn, "", false},
		{"too-long", redirect + strings.Repeat("x", 2048), redirect, "", false},
		{"cancel", "timeout", "timeout", "", false},
	} {
		t.Run(s.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if s.name == "cancel-partial" {
					time.AfterFunc(100*time.Millisecond, cancel)
				}
				if s.name == "cancel" {
					time.AfterFunc(10*time.Millisecond, cancel)
				}
				var calls atomic.Int32
				start := time.Now()
				result := PortalQuery(ctx, portalProbe(func(r *http.Request) (*http.Response, error) {
					calls.Add(1)
					if r.Method != "GET" || r.Body != nil || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
						t.Error("not anonymous")
					}
					value := s.a
					switch r.URL.String() {
					case monitorTargets[0]:
					case monitorTargets[1]:
						value = s.b
					default:
						t.Error("followed redirect or used HTTPS")
					}
					h := http.Header{}
					status := 302
					switch value {
					case "204":
						status = 204
					case "late-204":
						time.Sleep(2250 * time.Millisecond)
						status = 204
					case "200":
						status = 200
					case "failure":
						return nil, http.ErrHandlerTimeout
					case "timeout":
						<-r.Context().Done()
						return nil, r.Context().Err()
					case "duplicate":
						h["Location"] = []string{redirect, redirect}
					default:
						select {
						case <-time.After(25 * time.Millisecond):
						case <-r.Context().Done():
							return nil, r.Context().Err()
						}
						h.Set("Location", value)
					}
					return &http.Response{StatusCode: status, Request: r, Body: http.NoBody, Header: h}, nil
				}), entry)
				got, online := result.Query, result.Public
				if (s.name == "same-alias") != result.RequireEcho || strings.ContainsAny(result.Detail, ".?=:/") || strings.Contains(result.Detail, "secret") {
					t.Fatal("unverified or unredacted hint", result)
				}
				d := time.Since(start)
				synctest.Wait()
				if got != s.query || online != s.online || calls.Load() > 2 || d > 4*time.Second || s.name == "portal" && d != 50*time.Millisecond || s.a == "204" && calls.Load() != 1 || s.name == "cancel" && d != 10*time.Millisecond {
					t.Fatal(got, online, calls.Load(), d)
				}
				t.Log("discovery", d, "public", online, "portal", got != "")
			})
		})
	}
}

func TestSingle13PrimaryAndBackup(t *testing.T) {
	for _, tc := range []string{"public", "primary-stall", "primary-dns", "dual-landing", "landing-dns", "late-public"} {
		t.Run(tc, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				entry, _ := url.Parse(signIn)
				var calls atomic.Int32
				start := time.Now()
				got := PortalQuery(t.Context(), portalProbe(func(r *http.Request) (*http.Response, error) {
					calls.Add(1)
					primary := r.URL.String() == monitorTargets[0]
					if primary && tc == "primary-stall" {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					if primary && tc == "primary-dns" || !primary && tc == "landing-dns" {
						return nil, &net.DNSError{Err: "fixture"}
					}
					if !primary && tc == "late-public" {
						time.Sleep(2 * time.Second)
					}
					if tc == "public" || !primary && (tc == "primary-stall" || tc == "primary-dns" || tc == "late-public") {
						return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
					}
					return &http.Response{StatusCode: 302, Body: http.NoBody, Header: http.Header{"Location": {"https://fixture.invalid/start?" + ac + user}}}, nil
				}), entry)
				d := time.Since(start)
				synctest.Wait()
				expected := int32(2)
				if tc == "public" {
					expected = 1
				}
				if calls.Load() != expected || got.RequireEcho != (tc == "dual-landing") || got.Complete() != (tc == "dual-landing") || got.Public != (tc != "dual-landing" && tc != "landing-dns") || tc == "primary-stall" && d > 200*time.Millisecond {
					t.Fatal(calls.Load(), got, d)
				}
				t.Logf("HTTP=%d elapsed=%v public=%t pair=%t", calls.Load(), d, got.Public, got.Complete())
			})
		})
	}
}
