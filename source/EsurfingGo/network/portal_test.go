package network

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRouterWANRefreshedBeforeEachDetection(t *testing.T) {
	oldURL, oldProbes, oldLocal, oldAuto := captiveURLPrimary, portalProbeURLs, portalLocalIP, portalAutoIP
	defer func() {
		captiveURLPrimary, portalProbeURLs, portalLocalIP, portalAutoIP = oldURL, oldProbes, oldLocal, oldAuto
	}()
	wan := "100.2.10.20"
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("discovery must not submit credentials")
		}
		switch r.URL.Path {
		case "/probe":
			fmt.Fprintf(w, `<script>window.location.href = '/landing?wlanuserip=%s&amp;wlanacip=119.146.175.80';</script>`, wan)
		case "/entry":
			if got := r.URL.Query().Get("wlanuserip"); got != wan {
				t.Errorf("used stale/LAN address %q, want %q", got, wan)
			}
			fmt.Fprintf(w, `%s<config><auth-url>%s/auth</auth-url><ticket-url><![CDATA[%s/ticket?%s]]></ticket-url></config>%s`, portalStartTag, server.URL, server.URL, r.URL.RawQuery, portalEndTag)
		default:
			t.Errorf("unexpected discovery path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	captiveURLPrimary = server.URL + "/entry"
	portalProbeURLs = []string{server.URL + "/probe"}
	SetPortalDiscovery("192.168.1.101", true)
	for _, nextWAN := range []string{"100.2.10.20", "100.2.30.40"} {
		wan = nextWAN
		got := DetectConfigWithClient(NewHTTPClient(&testState{}), &testState{}, false)
		if got.Status != StatusRequireAuthorization || got.UserIP != wan || got.AcIP != "119.146.175.80" {
			t.Fatalf("unexpected config: %+v", got)
		}
	}
}

func TestPortalDiscoveryFallbackAndDirectConnection(t *testing.T) {
	oldProbes, oldLocal, oldAuto := portalProbeURLs, portalLocalIP, portalAutoIP
	defer func() { portalProbeURLs, portalLocalIP, portalAutoIP = oldProbes, oldLocal, oldAuto }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	portalProbeURLs = []string{server.URL}
	for _, tc := range []struct {
		name, local, manual, want string
		auto, fail                bool
	}{
		{"already online manual fallback", "192.168.1.101", "100.2.1.2", "100.2.1.2", true, false},
		{"LAN is never guessed", "192.168.1.101", "", "", true, true},
		{"manual wins over direct adapter", "100.2.9.8", "100.2.1.2", "100.2.1.2", true, false},
		{"manual opt out", "192.168.1.101", "100.2.1.2", "100.2.1.2", false, false},
		{"invalid manual", "192.168.1.101", "not-an-ip", "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			SetPortalDiscovery(tc.local, tc.auto)
			raw := "http://121.8.177.212:7001/index.cgi"
			if tc.manual != "" {
				raw += "?wlanuserip=" + tc.manual
			}
			resolved, err := resolvePortalEntry(server.Client(), raw)
			if (err != nil) != tc.fail {
				t.Fatalf("error=%v, expected fail=%v", err, tc.fail)
			}
			if err == nil {
				u, _ := url.Parse(resolved)
				if u.Query().Get("wlanuserip") != tc.want {
					t.Fatalf("wrong IP: %s", resolved)
				}
			}
		})
	}
}

func TestProbeReadsHTTPRedirectAndTicketConfig(t *testing.T) {
	for _, mode := range []string{"redirect", "ticket"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "redirect" && r.URL.Path == "/" {
					http.Redirect(w, r, "/portal?wlanuserip=100.2.3.4", 302)
					return
				}
				if mode == "ticket" {
					fmt.Fprint(w, `<ticket-url><![CDATA[http://campus.test/ticket?wlanuserip=100.2.3.4]]></ticket-url>`)
				}
			}))
			defer server.Close()
			found, online := probePortalIP(server.Client(), server.URL)
			if found == nil || online || found.Query().Get("wlanuserip") != "100.2.3.4" {
				t.Fatalf("found=%v online=%v", found, online)
			}
		})
	}
}

func TestExplicitManualAddressNeverProbesOrChangesAC(t *testing.T) {
	oldProbes, oldLocal, oldAuto := portalProbeURLs, portalLocalIP, portalAutoIP
	defer func() { portalProbeURLs, portalLocalIP, portalAutoIP = oldProbes, oldLocal, oldAuto }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("manual address must bypass discovery")
		w.WriteHeader(500)
	}))
	defer server.Close()
	portalProbeURLs = []string{server.URL}
	SetPortalDiscovery("192.168.1.101", true)
	raw := "http://campus.test/entry?wlanuserip=100.2.3.4&wlanacip=119.146.175.80"
	got, err := resolvePortalEntry(server.Client(), raw)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(got)
	if u.Query().Get("wlanuserip") != "100.2.3.4" || u.Query().Get("wlanacip") != "119.146.175.80" {
		t.Fatalf("manual config modified: %s", got)
	}
}
