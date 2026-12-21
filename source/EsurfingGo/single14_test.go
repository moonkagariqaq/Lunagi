package main

import (
	"bufio"
	"context"
	"esurfing/network"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

type probeSocket struct {
	net.Conn
	remote *net.TCPAddr
}

func (c probeSocket) RemoteAddr() net.Addr { return c.remote }

func TestRecentHTTPDiscovery(t *testing.T) {
	nic := adapter{Name: "eth", Index: 1, IP: "192.168.1.10", Gateway: "192.168.1.1"}
	entry, _ := url.Parse("http://192.0.2.3:7001/index.cgi")
	var memo recentPeers
	// Exercise the production HTTP parser and dial path without a DNS server or network.
	run := func(down, public, accept bool) (network.PortalEvidence, int32, bool) {
		var lookups atomic.Int32
		tr := &http.Transport{DialContext: func(ctx context.Context, proto, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			if net.ParseIP(host) == nil {
				lookups.Add(1)
				if down {
					return nil, &net.DNSError{Err: "fixture"}
				}
				switch host {
				case network.PrimaryHost:
					host = "192.0.2.4"
				case network.BackupHost:
					host = "192.0.2.5"
				default:
					return nil, fmt.Errorf("unexpected host")
				}
			}
			c, s := net.Pipe()
			go func() {
				defer s.Close()
				req, err := http.ReadRequest(bufio.NewReader(s))
				if err != nil {
					return
				}
				want := network.PrimaryHost
				if host == "192.0.2.5" {
					want = network.BackupHost
				}
				if req.Host != want || req.URL.Path != "/generate_204" {
					return
				}
				if public {
					fmt.Fprint(s, "HTTP/1.1 204 No Content\r\n\r\n")
					return
				}
				fmt.Fprint(s, "HTTP/1.1 302 Found\r\nLocation: http://landing.invalid/page?wlanacip=192.0.2.1&wlanuserip=192.0.2.2\r\nContent-Length: 0\r\n\r\n")
			}()
			return probeSocket{c, &net.TCPAddr{IP: net.ParseIP(host), Port: 80}}, nil
		}}
		defer tr.CloseIdleConnections()
		finish := memo.bind(tr, nic)
		result := network.PortalQuery(t.Context(), tr, entry)
		return result, lookups.Load(), finish(accept)
	}
	if r, n, _ := run(false, false, true); !r.RequireEcho || n != 2 {
		t.Fatal(r, n)
	}
	memo.at = time.Now().Add(-10 * time.Minute)
	fresh := memo
	if r, n, used := run(true, false, true); !r.Complete() || !r.RequireEcho || !used || n != 0 {
		t.Fatal(r, n, used)
	}
	if memo != fresh {
		t.Fatal("refreshed TTL")
	}
	if r, n, used := run(true, false, false); !r.Complete() || !used || n != 0 {
		t.Fatal(r, n, used)
	}
	if r, n, used := run(true, false, false); r.Complete() || used || n != 2 {
		t.Fatal(r, n, used)
	}
	memo = fresh
	if r, n, used := run(true, true, false); !r.Public || r.Complete() || !used || n != 0 {
		t.Fatal(r, n, used)
	}
	for _, change := range []string{"gateway", "expired", "rejected"} {
		memo = fresh
		switch change {
		case "gateway":
			memo.nic.Gateway = "192.168.1.2"
		case "expired":
			memo.at = time.Now().Add(-16 * time.Minute)
		case "rejected":
			memo = recentPeers{}
			run(false, false, false)
		}
		if r, n, used := run(true, false, false); r.Complete() || used || n != 2 {
			t.Fatal(change, r, n, used)
		}
	}
}
