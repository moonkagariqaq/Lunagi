package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// Keep the previous deterministic tie-break, but only among preferred,
// usable addresses from the same OS snapshot as the gateway.
func (a *adapter) considerIP(ip net.IP, preferred bool) {
	if v := ip.To4(); preferred && v != nil && v.IsGlobalUnicast() {
		if s := v.String(); a.IP == "" || s < a.IP {
			a.IP = s
		}
	}
}

func boundTransport(address string, systemIndex int) (*http.Transport, error) {
	localIP := net.ParseIP(address).To4()
	if localIP == nil {
		return nil, fmt.Errorf("invalid bound IPv4 address")
	}
	// Create a dialer that binds to this interface's IP
	localAddr := &net.TCPAddr{IP: localIP}
	dialer := &net.Dialer{
		LocalAddr: localAddr,
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   interfaceControl(systemIndex),
	}

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(dnsTrace(ctx, systemIndex), "tcp4", addr)
		},
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return transport, nil
}
