package main

import (
	"esurfing/cipher"
	"esurfing/network"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTicketOnly(t *testing.T) {
	for _, reply := range []string{"<response><ticket>fixture</ticket></response>", "<response><response-code>7</response-code></response>"} {
		var calls atomic.Int32
		local, _ := cipher.NewCipher(observedID)
		var srv *httptest.Server
		srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			switch r.URL.Path {
			case "/portal":
				fmt.Fprintf(w, "<!--//config.campus.js.chinatelecom.com<auth-url>%s/login</auth-url><ticket-url>%s/ticket.cgi?wlanacip=192.0.2.1&amp;wlanuserip=192.0.2.2</ticket-url>//config.campus.js.chinatelecom.com-->", srv.URL, srv.URL)
			case "/ticket.cgi":
				b, _ := io.ReadAll(r.Body)
				if string(b) == network.InitialID {
					fmt.Fprint(w, fakeFrame())
					return
				}
				fmt.Fprint(w, local.Encrypt(reply))
			default:
				t.Error("unexpected login")
			}
		}))
		o, _ := configuredOrigin(srv.URL)
		hc, e := newTrustedHTTPClient(o, srv.Client().Transport.(*http.Transport))
		if e != nil {
			t.Fatal(e)
		}
		c := &Client{origin: o, httpClient: hc}
		e = c.acquireTicket(t.Context(), srv.URL+"/portal", func() bool { return true }, &authTiming{})
		if (e == nil) != (c.states.ticket == "fixture") {
			t.Fatal("invalid ticket result")
		}
		c.resetSession()
		hc.CloseIdleConnections()
		srv.Close()
		if (e == nil) != (reply == "<response><ticket>fixture</ticket></response>") || calls.Load() != 3 || c.states.logged || c.states.ticket != "" || c.session.IsInitialized() {
			t.Fatal("ticket boundary")
		}
	}
}
