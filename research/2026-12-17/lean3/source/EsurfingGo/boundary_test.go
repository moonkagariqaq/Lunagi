package main

import (
	"crypto/tls"

	"esurfing/network"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNegotiationBoundary(t *testing.T) {
	const addr = "http://192.0.2.12:7001"
	unknown := strings.Replace(fakeFrame(), observedID, "58FD3FCA-C8BC-4547-9DA5-6FAEE884F26E", 1)
	for _, tc := range []struct {
		name, first, second string
		ok                  bool
		posts               int
	}{
		{"rotation", unknown, fakeFrame(), true, 2},
		{"limit", unknown, unknown, false, 4},

		{"malformed", "001", "", false, 1},
		{"known", fakeFrame(), "", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			ids := map[string]bool{}
			last := ""
			rt := fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
				data := "<!--//config.campus.js.chinatelecom.com<auth-url>" + addr + "/auth.cgi</auth-url><ticket-url>" + addr + "/ticket.cgi?wlanacip=192.0.2.1&amp;wlanuserip=192.0.2.2</ticket-url>//config.campus.js.chinatelecom.com-->"
				id := r.Header.Get("Client-ID")
				if r.Method == "GET" {
					if id == "" || ids[id] {
						t.Fatal("stale discovery session")
					}
					ids[id] = true
					last = id
				} else if id != last || id == "" {
					t.Fatal("session mismatch")
				}
				if r.Method == "POST" {
					n++
					b, _ := io.ReadAll(r.Body)
					r.Body.Close()
					if n > tc.posts || string(b) != network.InitialID || r.URL.Path != "/ticket.cgi" {
						t.Fatal("unexpected POST")
					}
					data = tc.first
					if n >= 2 {
						data = tc.second
					}
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{}}, nil
			})
			o, _ := network.ParseLegacyHTTP(addr)
			c := &Client{legacy: o, httpClient: &http.Client{Transport: rt}}
			// Simulate binding loss between anonymous negotiation and any ticket.
			err := c.acquireTicket(t.Context(), addr+"/index.cgi", func() bool { return !c.session.IsInitialized() }, &authTiming{})
			if err == nil || (err.Error() == "binding/changed") != tc.ok || c.session.IsInitialized() != tc.ok {
				t.Fatal("negotiation", err)
			}
			c.resetSession()
			if n != tc.posts || len(ids) != tc.posts || c.session.IsInitialized() || c.states.logged {
				t.Fatal("probe boundary")
			}
		})
	}
}
func TestUntrustedCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected HTTP") }))
	defer srv.Close()
	o, _ := configuredOrigin(srv.URL)
	hc, e := newTrustedHTTPClient(o, &http.Transport{})
	if e != nil {
		t.Fatal(e)
	}
	defer hc.CloseIdleConnections()
	if _, e = hc.Get(srv.URL); e == nil {
		t.Fatal("untrusted certificate accepted")
	}
	if _, e = newTrustedHTTPClient(o, &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}); e == nil {
		t.Fatal("insecure client accepted")
	}
}
func TestAddressChangeStopsNegotiation(t *testing.T) {
	const addr = "http://example.invalid:7001"
	rt := fakeRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" {
			t.Fatal("sent after address change")
		}
		data := "<!--//config.campus.js.chinatelecom.com<ticket-url>" + addr + "/ticket.cgi?wlanacip=192.0.2.1</ticket-url>//config.campus.js.chinatelecom.com-->"
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{}}, nil
	})
	c := &Client{httpClient: &http.Client{Transport: rt}}
	if fixtureLogin(t, c, addr+"/index.cgi", func() bool { return false }) == nil {
		t.Fatal("expected stop")
	}
}
