package network

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLegacyClientAddressDiscovery(t *testing.T) {
	const origin = "http://192.0.2.12:7001"
	l, err := ParseLegacyHTTP(origin)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ name, location, content, want string }{
		{"redirect", origin + "/index.cgi?wlanacip=192.0.2.1&wlanuserip=192.0.2.2", "", "192.0.2.2"},
		{"html", "", "<ticket-url>" + origin + "/ticket.cgi?wlanacip=192.0.2.1&amp;wlanuserip=192.0.2.2</ticket-url>", ""},
		{"script", "", "location.replace('" + origin + "/index.cgi?wlanacip=192.0.2.1&wlanuserip=192.0.2.2')", ""},
		{"foreign_host", "http://192.0.2.13:7001/index.cgi?wlanacip=192.0.2.1&wlanuserip=192.0.2.2", "", ""},
		{"wrong_ac", origin + "/index.cgi?wlanacip=192.0.2.3&wlanuserip=192.0.2.2", "", ""},
		{"duplicate_ip", origin + "/index.cgi?wlanacip=192.0.2.1&wlanuserip=192.0.2.2&wlanuserip=192.0.2.3", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rt := cancelTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "connectivitycheck.platform.hicloud.com" && req.URL.Host != "wifi.vivo.com.cn" || req.Method != http.MethodGet || req.Body != nil {
					t.Errorf("unexpected probe: %s", req.URL.Host)
				}
				h := http.Header{}
				status := 200
				if tt.location != "" {
					h.Set("Location", tt.location)
					status = 302
				}
				return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(tt.content))}, nil
			})
			entry, _ := url.Parse(origin + "/index.cgi")
			hint := PortalQuery(t.Context(), rt, entry)
			// A distinct page can supply candidate addresses only when the
			// configured endpoint subsequently echoes both, never on its own.
			if tt.name == "foreign_host" {
				if !hint.RequireEcho || l.Allows(tt.location) {
					t.Fatal("untrusted page authorized")
				}
				return
			}
			got := l.PortalAddressFor(entry.String()+"?"+hint.Query, "192.0.2.1")
			if got != tt.want {
				t.Fatalf("address=%q, expected=%q", got, tt.want)
			}
		})
	}
}
func TestDirectCampusAddressIsExplicit(t *testing.T) {
	for _, address := range []string{"192.168.1.23", "100.72.10.20"} {
		if LocalCampusIPv4(address, false) != "" || LocalCampusIPv4(address, true) != address {
			t.Fatal("private or shared address must require direct connection")
		}
	}
	if LocalCampusIPv4("169.254.0.1", true) != "" {
		t.Fatal("link-local address is not a campus address")
	}
}
