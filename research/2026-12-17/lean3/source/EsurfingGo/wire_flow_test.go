package main

import (
	"context"
	"esurfing/cipher"
	"esurfing/network"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const observedID = "0A4E0BB5-A13D-4FB1-A5C5-D78F1D92CE64"

func fakeFrame() string { return "001" + string(byte(64)) + strings.Repeat("a", 64) + "$" + observedID }

type fakeRoundTrip func(*http.Request) (*http.Response, error)

func (f fakeRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// Exercise the service protocol boundaries without a GUI or legacy stdin path.
func fixtureLogin(t *testing.T, c *Client, portal string, valid func() bool) error {
	ctx := t.Context()
	defer func() {
		if !c.states.logged {
			c.resetSession()
		}
	}()
	if err := c.acquireTicket(ctx, portal, valid, &authTiming{}); err != nil {
		return err
	}
	if !valid() || c.states.ticket == "" {
		t.Fatal("missing ticket or binding")
	}
	err := c.login(ctx, Options{LoginUser: "fixture", LoginPassword: "fixture-secret"})
	return c.finishLogin(ctx, valid, err)
}
func TestACOnlyAnonymous(t *testing.T) {
	const addr = "http://example.invalid:7001"
	calls := 0
	transport := fakeRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Header.Get("User-Agent") != "CCTP/WinSVR5/1068" {
			t.Fatal("not the Windows profile")
		}
		var data string
		switch calls {
		case 1:
			if req.URL.Path != "/index.cgi" || req.Method != "GET" {
				t.Fatal("not discovery")
			}
			data = "<!--//config.campus.js.chinatelecom.com<ticket-url>" + addr + "/ticket.cgi?wlanacip=192.0.2.1</ticket-url><auth-url>" + addr + "/auth.cgi</auth-url>//config.campus.js.chinatelecom.com-->"
		case 2:
			body, _ := io.ReadAll(req.Body)
			req.Body.Close()
			if req.URL.Path != "/ticket.cgi" || req.Method != "POST" || string(body) != network.InitialID || req.Header.Get("Algo-ID") != network.InitialID || req.Header.Get("Cookie") != "" {
				t.Fatal("unexpected anonymous POST")
			}
			data = fakeFrame()
		default:
			t.Fatal("sent extra message on untrusted transport")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{"Error-Code": {"200"}}}, nil
	})
	c := &Client{httpClient: &http.Client{Transport: transport}}
	if fixtureLogin(t, c, addr+"/index.cgi", func() bool { return true }) == nil || calls != 2 || c.states.logged || c.session.IsInitialized() || c.states.ticket != "" || c.states.UserIP != "" || c.states.algoID != network.InitialID {
		t.Fatal("bad negotiation boundary")
	}
}
func TestLocalTLSFlow(t *testing.T) {
	for _, id := range []string{observedID, "023BD049-E130-4FBF-AB73-800FA2E38948", "0E045477-EF58-46D8-BEE5-8D9D577C91F3", "262A30B9-FE27-4206-B57A-3CB44E2A1138"} {
		t.Run(id[:8], func(t *testing.T) { testProfileFlow(t, id, false) })
	}
}
func TestLocalTLSLoginWithRedirectedAddress(t *testing.T) {
	testProfileFlow(t, observedID, true)
}
func testProfileFlow(t *testing.T, id string, redirect bool) {
	for _, code := range []string{"<response-code>0</response-code>", "", "<response-code>7</response-code>", "<response-code>0</response-code><response-code>7</response-code>"} {
		local, _ := cipher.NewCipher(id)
		paths := make(chan string, 10)
		var srv *httptest.Server
		srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			paths <- r.URL.Path
			if redirect && r.URL.Path == "/portal" {
				w.Header().Set("Location", "/verified-portal?wlanacip=192.0.2.1&wlanuserip=192.0.2.2")
				w.WriteHeader(302)
				return
			}
			if r.URL.Path == "/portal" || r.URL.Path == "/verified-portal" {
				query := "wlanacip=192.0.2.1"
				if !redirect {
					query += "&amp;wlanuserip=192.0.2.2"
				}
				fmt.Fprintf(w, "<!--//config.campus.js.chinatelecom.com<auth-url>%s/login</auth-url><ticket-url>%s/ticket.cgi?%s</ticket-url>//config.campus.js.chinatelecom.com-->", srv.URL, srv.URL, query)
				return
			}
			b, _ := io.ReadAll(r.Body)
			if string(b) == network.InitialID {
				w.Header().Set("Error-Code", "200")
				fmt.Fprint(w, strings.Replace(fakeFrame(), observedID, id, 1))
				return
			}
			clear := local.Decrypt(string(b))
			if !strings.Contains(clear, "<user-agent>"+network.UserAgent+"</user-agent>") || r.Header.Get("Algo-ID") != id {
				t.Error("bad protected request")
			}
			if strings.Contains(clear, "fixture-secret") != (r.URL.Path == "/login") {
				t.Error("credential placement")
			}
			switch r.URL.Path {
			case "/ticket.cgi":
				if !strings.Contains(clear, "<ipv4>192.0.2.2</ipv4>") || (redirect && r.URL.Query().Get("wlanuserip") != "") {
					t.Error("ticket must use the verified session address without rewriting the endpoint")
				}
				fmt.Fprint(w, local.Encrypt("<response><ticket>abc&amp;x</ticket></response>"))
			case "/login":
				if !strings.Contains(clear, "<ticket>abc&amp;x</ticket>") {
					t.Error("ticket encoding")
				}
				fmt.Fprint(w, local.Encrypt("<response>"+code+"<keep-url>"+srv.URL+"/keep</keep-url><term-url>"+srv.URL+"/term</term-url></response>"))
			case "/keep", "/term":
				fmt.Fprint(w, local.Encrypt("<response><response-code>0</response-code></response>"))
			default:
				t.Error("unexpected request")
			}
		}))
		origin, e := configuredOrigin(srv.URL)
		if e != nil {
			t.Fatal(e)
		}
		hc, e := newTrustedHTTPClient(origin, srv.Client().Transport.(*http.Transport))
		if e != nil {
			t.Fatal(e)
		}
		c := &Client{origin: origin, httpClient: hc}
		err := fixtureLogin(t, c, srv.URL+"/portal", func() bool { return true })
		valid := code == "<response-code>0</response-code>"
		if (err == nil) != valid || c.states.logged != valid {
			t.Fatal("result validation")
		}
		if valid {
			if e := c.heartbeat(context.Background(), c.states.ticket); e != nil {
				t.Fatal(e)
			}
			c.Term(context.Background())
			if c.states.logged || c.states.ticket != "" || c.session.IsInitialized() || c.keepURL != "" || c.termURL != "" {
				t.Fatal("stale logout")
			}
		} else if c.session.IsInitialized() || c.states.ticket != "" || c.states.algoID != network.InitialID {
			t.Fatal("stale state")
		}
		hc.CloseIdleConnections()
		srv.Close()
		close(paths)
		var got []string
		for p := range paths {
			got = append(got, p)
		}
		want := "/portal,/ticket.cgi,/ticket.cgi,/login"
		if redirect {
			want = "/portal,/verified-portal,/ticket.cgi,/ticket.cgi,/login"
		}
		if valid {
			want += ",/keep,/term"
		}
		if strings.Join(got, ",") != want {
			t.Fatal("bad lifecycle")
		}
	}
}
