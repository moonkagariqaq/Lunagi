package network

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type testState struct{}

func (*testState) GetClientID() string { return "fixture" }
func (*testState) GetAlgoID() string   { return InitialID }
func (*testState) GetSchoolID() string { return "" }
func (*testState) GetDomain() string   { return "" }
func (*testState) GetArea() string     { return "" }
func (*testState) SetArea(string)      {}
func (*testState) SetSchoolID(string)  {}
func (*testState) SetDomain(string)    {}

func TestRejectPostReplay(t *testing.T) {
	hits := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Location", "/next")
		w.WriteHeader(307)
	}))
	defer srv.Close()
	client := srv.Client()
	if _, err := PostContext(t.Context(), client, srv.URL+"/start", "fixture", &testState{}); err == nil || hits != 1 {
		t.Fatal("redirect replay")
	}
	if _, err := PostContext(t.Context(), client, "http://example.invalid:7001/ticket.cgi", "fixture", &testState{}); err == nil {
		t.Fatal("plain post")
	}
}
func TestPartialAndMalformed(t *testing.T) {
	entry, _ := url.Parse("http://example.invalid:7001/index.cgi")
	base := "<ticket-url>http://example.invalid:7001/ticket.cgi?wlanacip=192.0.2.1"
	for _, extra := range []string{"", "&amp;wlanuserip=192.0.2.2", "&#38;wlanuserip=192.0.2.2"} {
		c, e := parseConfig(base+extra+"</ticket-url>", entry)
		if e != nil || (extra == "") != (c.UserIP == "") {
			t.Fatal("lost or invented field")
		}
	}
	for _, s := range []string{base + "&amp;wlanacip=192.0.2.1</ticket-url>", strings.Replace(base, "example", "foreign", 1) + "</ticket-url>", base + "&token=x</ticket-url>", base + "&wlanuserip=invalid</ticket-url>"} {
		if _, err := parseConfig(s, entry); err == nil {
			t.Fatal("untrusted ticket accepted")
		}
	}
	if val := portalField("<a><![CDATA[?x=&amp;]]></a>", "a"); val != "?x=&amp;" {
		t.Fatal(val)
	}
	for _, v := range []struct {
		code, body string
		good       bool
	}{{"3", "", false}, {"3", "nonempty", false}, {"200", "valid", true}, {"0", "oversize", false}} {
		_, e := new(AuthResponseError).read(&http.Response{StatusCode: 200, Header: http.Header{"Error-Code": []string{v.code}}, Body: io.NopCloser(strings.NewReader(v.body))}, 5, true)
		if (e == nil) != v.good {
			t.Fatal(v, e)
		}
	}
}

func TestRedirectAddressIsNotImplicitOrPlain(t *testing.T) {
	const plain = "http://campus.example.test:7001"
	c := &http.Client{Transport: cancelTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.RawQuery == "" {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"/index.cgi?wlanacip=192.0.2.1&wlanuserip=192.0.2.2"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(portalStartTag + "<ticket-url>" + plain + "/ticket.cgi?wlanacip=192.0.2.1</ticket-url>" + portalEndTag))}, nil
	})}
	got, err := DiscoverContext(t.Context(), c, &testState{}, plain+"/index.cgi")
	if err != nil || got.UserIP != "" {
		t.Fatal("plain redirect cannot supply a trusted address", err)
	}
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/first" {
			w.Header().Set("Location", "/index.cgi")
			w.WriteHeader(302)
			return
		}
		_, _ = io.WriteString(w, portalStartTag+"<ticket-url>"+srv.URL+"/ticket.cgi?wlanacip=192.0.2.1</ticket-url>"+portalEndTag)
	}))
	defer srv.Close()
	got, err = DiscoverContext(t.Context(), srv.Client(), &testState{}, srv.URL+"/first?wlanacip=192.0.2.1&wlanuserip=192.0.2.2")
	if err != nil || got.UserIP != "" {
		t.Fatal("inherited an address not explicitly supplied by verified redirect", err)
	}
}
