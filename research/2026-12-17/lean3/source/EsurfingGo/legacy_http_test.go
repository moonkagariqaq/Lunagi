package main

import (
	"context"
	"esurfing/cipher"
	"esurfing/network"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExplicitLegacyHTTPAccountLogin(t *testing.T) {
	const origin = "http://192.0.2.12:7001"
	for _, test := range []struct {
		name, authHost string
		redirect       bool
	}{
		{"full", origin, false}, {"cluster", origin, false}, {"relative", origin, false}, {"no_keep", origin, false}, {"bad_beat", origin, false},
		{"absent_ok", origin, false}, {"absent_offline", origin, false}, {"xml_error", origin, false}, {"empty102", origin, false},
		{"discover_client_address", origin, false},
		{"d245_long_field_and_client_discovery", origin, false},
		{"wuyi_52116_128_and_client_discovery", origin, false},
		{"alternate_header", origin, false},
		{"unknown_then_supported", origin, false},
		{"unknown_exhausted", origin, false},
		{"foreign_config", "http://192.0.2.13:7001", false},
		{"redirect", origin, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			wuyi52116 := test.name == "wuyi_52116_128_and_client_discovery"
			longField := test.name == "d245_long_field_and_client_discovery" || wuyi52116
			discoverAddress := test.name == "discover_client_address" || longField
			id := observedID
			if longField {
				id = windowsLongFieldID
			}
			if wuyi52116 {
				id = "52116A19-3222-40F0-A117-DC377BED0D3E"
			}
			local, _ := cipher.NewCipher(id)
			negotiations, portals := 0, 0
			paths := make(chan string, 12)

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path == "/keep.cgi" || req.URL.Path == "/term.cgi" {
					wantQuery := ""
					if req.URL.Path == "/term.cgi" && test.name == "relative" {
						wantQuery = "opaque=fixture"
					}
					if req.URL.RawQuery != wantQuery || "http://"+req.Host != origin {
						t.Error("unapproved session destination")
					}
				}
				paths <- req.URL.Path
				if req.URL.Path == "/index.cgi" {
					portals++
					if discoverAddress {
						got := req.URL.Query().Get("wlanuserip")
						if (portals == 1 && got != "") || (portals == 2 && got != "192.0.2.2") {
							t.Errorf("unexpected client address at portal request %d", portals)
						}
					}

					fmt.Fprintf(w, "<!--//config.campus.js.chinatelecom.com<auth-url>%s/auth.cgi</auth-url><ticket-url>%s/ticket.cgi?wlanacip=192.0.2.1</ticket-url>//config.campus.js.chinatelecom.com-->", test.authHost, origin)
					return
				}
				raw, _ := io.ReadAll(req.Body)
				if string(raw) == network.InitialID {
					w.Header().Set("Error-Code", "200")
					negotiations++
					if test.name == "unknown_exhausted" || (test.name == "unknown_then_supported" && negotiations == 1) {
						fmt.Fprint(w, strings.Replace(fakeFrame(), observedID, "DF4FF2CD-3387-4377-9A91-E90E05081073", 1))
					} else if longField {
						frame := syntheticD245Frame()
						copy(frame[133:], id)
						if wuyi52116 {
							frame = frame[:24762]
						}
						_, _ = w.Write(frame)
					} else if test.name == "alternate_header" {
						fmt.Fprint(w, "002"+fakeFrame()[3:])
					} else {
						fmt.Fprint(w, fakeFrame())
					}
					return
				}
				clear := local.Decrypt(string(raw))
				if req.URL.Path == "/auth.cgi" && (test.name == "no_keep" || test.name == "bad_beat") && !strings.Contains(clear, "<passwd>") {
					if strings.Contains(clear, "fixture-secret") || !strings.Contains(clear, "<ticket>fixture-ticket</ticket>") {
						t.Error("invalid fallback heartbeat")
					}
					if test.name == "bad_beat" {
						fmt.Fprint(w, local.Encrypt("<response><response-code>9</response-code></response>"))
						return
					}
					fmt.Fprint(w, local.Encrypt("<response><interval>43</interval></response>"))
					return
				}
				if strings.Contains(string(raw), "fixture-secret") || strings.Contains(clear, "fixture-secret") != (req.URL.Path == "/auth.cgi") {
					t.Error("incorrect credential placement")
				}
				switch req.URL.Path {
				case "/ticket.cgi":
					if !strings.Contains(clear, "<ipv4>192.0.2.2</ipv4>") {
						t.Error("missing configured address")
					}
					fmt.Fprint(w, local.Encrypt("<response><response-code>0</response-code><ticket>fixture-ticket</ticket></response>"))
				case "/auth.cgi":
					if !strings.Contains(clear, "<ticket>fixture-ticket</ticket>") {
						t.Error("incorrect ticket")
					}
					switch test.name {
					case "no_keep", "bad_beat":
						fmt.Fprint(w, local.Encrypt("<response><term-url>"+origin+"/term.cgi</term-url></response>"))
						return
					case "cluster", "relative":
						w.Header().Set("Error-Code", "0")
						hint := "http://192.0.2.99:7001"
						if test.name == "relative" {
							hint = ""
						}
						fmt.Fprint(w, local.Encrypt("<response><response-code>0</response-code><keep-url>"+hint+"/keep.cgi?opaque=discard</keep-url><term-url>"+hint+"/term.cgi?opaque=fixture</term-url></response>"))
						return
					case "absent_ok", "absent_offline":
						w.Header().Set("Error-Code", "0")
						fmt.Fprint(w, local.Encrypt("<response><keep-url>"+origin+"/keep.cgi</keep-url><term-url>"+origin+"/term.cgi</term-url></response>"))
						return
					case "xml_error":
						w.Header().Set("Error-Code", "0")
						fmt.Fprint(w, local.Encrypt("<response><response-code>7</response-code></response>"))
						return
					case "empty102":
						w.Header().Set("Error-Code", "102")
						return
					}
					if test.redirect {
						w.Header().Set("Location", origin+"/unexpected")
						w.WriteHeader(307)
						return
					}
					fmt.Fprint(w, local.Encrypt("<response><response-code>0</response-code><keep-url>"+origin+"/keep.cgi</keep-url><term-url>"+origin+"/term.cgi</term-url></response>"))
				case "/keep.cgi", "/term.cgi":
					if test.name == "full" && req.URL.Path == "/term.cgi" {
						w.Header().Set("Error-Code", "0")
						return
					}
					fmt.Fprint(w, local.Encrypt("<response><response-code>0</response-code></response>"))
				default:
					t.Error("unexpected request")
				}
			}))
			defer srv.Close()
			base := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if addr != "192.0.2.12:7001" {
					t.Error("unexpected destination dial")
					return nil, fmt.Errorf("unexpected destination")
				}
				return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
			}}
			mode, err := network.ParseLegacyHTTP(origin)
			if err != nil {
				t.Fatal(err)
			}
			hc, err := mode.Client(base)
			if err != nil {
				t.Fatal(err)
			}
			defer hc.CloseIdleConnections()
			c := &Client{legacy: mode, httpClient: hc}
			portal := origin + "/index.cgi?wlanacip=192.0.2.1&wlanuserip=192.0.2.2"
			if discoverAddress {
				portal = origin + "/index.cgi?wlanacip=192.0.2.1"
				c.resolveLegacyAddress = func(_ context.Context, ac string) (string, string) {
					if ac != "192.0.2.1" {
						t.Errorf("unexpected controller")
					}
					return "192.0.2.2", "address_from_campus_redirect"
				}
			}
			c.confirmLegacy = func() bool { return test.name != "absent_offline" }
			err = fixtureLogin(t, c, portal, func() bool { return true })
			want := "/index.cgi"
			if test.name == "cluster" || test.name == "relative" || test.name == "no_keep" || test.name == "absent_ok" || test.name == "full" || test.name == "unknown_then_supported" || test.name == "alternate_header" || discoverAddress {
				if err != nil || !c.states.logged {
					t.Fatalf("expected login: %v", err)
				}
				if err = c.heartbeat(context.Background(), c.states.ticket); err != nil {
					t.Fatal(err)
				}
				if test.name == "no_keep" && c.keepRetry != 43*time.Second {
					t.Fatal("interval not adopted")
				}
				c.Term(context.Background())
				if c.keepRetry != 0 || c.states.ticket != "" || c.session.IsInitialized() {
					t.Fatal("logout retained session")
				}
				if c.states.logged {
					t.Error("logout not recognized")
				}
				if test.name == "unknown_then_supported" {
					want += ",/ticket.cgi,/index.cgi"
				}
				if discoverAddress {
					want += ",/index.cgi"
				}
				want += ",/ticket.cgi,/ticket.cgi,/auth.cgi"
				switch test.name {
				case "no_keep":
					want += ",/auth.cgi,/auth.cgi,/term.cgi"
				case "cluster", "relative", "absent_ok":
					want += ",/keep.cgi,/keep.cgi,/term.cgi"
				default:
					want += ",/keep.cgi,/term.cgi"
				}
			} else {
				if err == nil || c.states.logged {
					t.Fatal("unexpected login")
				}
				if test.name == "bad_beat" {
					want += ",/ticket.cgi,/ticket.cgi,/auth.cgi,/auth.cgi"
				}
				if test.name == "unknown_exhausted" {
					want += strings.Repeat(",/ticket.cgi,/index.cgi", 3) + ",/ticket.cgi"
				}
				if reason := map[string]string{"absent_offline": "missing_response_code", "xml_error": "xml_rejected", "empty102": "empty_body"}[test.name]; reason != "" {
					want += ",/ticket.cgi,/ticket.cgi,/auth.cgi"
					d, ok := err.(*network.AuthResponseError)
					if !ok || d.Status != 200 || d.Reason != reason || d.BusinessCode == nil {
						t.Fatalf("diagnostic %v", err)
					}
					if test.name == "xml_error" && (d.XMLCode == nil || *d.XMLCode != 7 || d.BodyBytes == 0) {
						t.Fatal("lost XML code")
					}
					if test.name == "empty102" && *d.BusinessCode != 102 {
						t.Fatal("lost header")
					}
				}
				if test.redirect {
					want += ",/ticket.cgi,/ticket.cgi,/auth.cgi"
				}
			}
			hc.CloseIdleConnections()
			srv.Close()
			close(paths)
			var actual []string
			for path := range paths {
				actual = append(actual, path)
			}
			if strings.Join(actual, ",") != want {
				t.Fatalf("%v, want %s", actual, want)
			}
		})
	}
}
