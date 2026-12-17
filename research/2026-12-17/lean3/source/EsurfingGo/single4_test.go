package main

import (
	"context"
	"errors"
	"esurfing/network"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSingle4FreshEntry(t *testing.T) {
	const path = "http://192.0.2.12:7001/index.cgi"
	for _, old := range []string{"", "?wlanuserip=192.0.2.9", "?wlanuserip=192.0.2.9&wlanacip=192.0.2.1"} {
		for _, r := range []route{{}, {Router: true}} {
			r.Portal = path + old
			if !r.valid() {
				t.Fatal("legacy profile rejected")
			}
			u, _ := r.endpoint()
			if u.String() != path {
				t.Fatal(u)
			}
		}
	}
}

func TestSingle4AddressPolicy(t *testing.T) {
	const origin = "http://192.0.2.12:7001"
	for _, kind := range []string{"direct", "direct-unconfirmed", "router", "fresh-pair", "config-pair", "stale-pair", "router-refresh", "missing-wan", "conflict"} {
		t.Run(kind, func(t *testing.T) {
			reads := 0
			getWAN := func(context.Context, adapter, http.RoundTripper) string {
				reads++
				if kind == "missing-wan" {
					return ""
				}
				return fmt.Sprintf("192.0.2.%d", reads+3)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/index.cgi" {
					t.Error("only anonymous config reads allowed")
				}
				ac, user := r.URL.Query().Get("wlanacip"), r.URL.Query().Get("wlanuserip")
				if (ac == "") != (user == "") {
					t.Error("one-sided query")
				}
				extra := ""
				if kind == "direct" && user != "" {
					extra = "&wlanuserip=192.0.2.2"
				}
				if kind == "config-pair" || kind == "conflict" && user != "" {
					extra = "&wlanuserip=192.0.2.7"
				}
				fmt.Fprintf(w, "<!--//config.campus.js.chinatelecom.com<auth-url>%s/auth.cgi</auth-url><ticket-url>%s/ticket.cgi?wlanacip=192.0.2.1%s</ticket-url>//config.campus.js.chinatelecom.com-->", origin, origin, extra)
			}))
			defer srv.Close()
			mode, _ := network.ParseLegacyHTTP(origin)
			hc, _ := mode.Client(&http.Transport{DialContext: func(ctx context.Context, n, a string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
			}})
			defer hc.CloseIdleConnections()
			for round := 1; round <= 2; round++ {
				l := campus{router: kind != "direct" && kind != "direct-unconfirmed", nic: adapter{IP: "192.0.2.2"}}
				c := Client{legacy: mode, httpClient: hc}
				c.resolveLegacyAddress = func(ctx context.Context, ac string) (string, string) {
					return l.missingAddress(ctx, &authTiming{}, getWAN)
				}
				entry := origin + "/index.cgi"
				want := fmt.Sprintf("192.0.2.%d", round+3)
				switch kind {
				case "direct":
					want = "192.0.2.2"
				case "fresh-pair":
					entry += "?wlanacip=192.0.2.1&wlanuserip=192.0.2.8"
					want = "192.0.2.8"
				case "stale-pair":
					entry += "?wlanacip=192.0.2.3&wlanuserip=192.0.2.9"
				case "config-pair":
					want = "192.0.2.7"
				}
				err := c.discover(t.Context(), &entry, true, func() bool { return true })
				if kind == "direct-unconfirmed" || kind == "missing-wan" || kind == "conflict" || kind == "stale-pair" {
					if err == nil || admissionReason(err) == "other" {
						t.Fatal(err)
					}
				} else if err != nil || c.states.UserIP != want {
					t.Fatal(err, c.states.UserIP, want)
				}
				switch kind {
				case "direct", "direct-unconfirmed", "fresh-pair", "config-pair", "stale-pair":
					if reads != 0 {
						t.Fatal("unneeded router call")
					}
				default:
					if reads != round {
						t.Fatal("stale WAN used")
					}
				}
				if kind != "router-refresh" {
					break
				}
			}
		})
	}
	if admissionReason(errors.New("http://private.example/?ticket=secret")) != "other" {
		t.Fatal("unredacted error")
	}
}
