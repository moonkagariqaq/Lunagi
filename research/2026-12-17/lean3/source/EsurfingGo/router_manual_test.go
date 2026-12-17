package main

import (
	"net"
	"testing"
)

func TestWANSourcePolicy(t *testing.T) {
	for _, tc := range []struct {
		gate              string
		automatic, manual bool
	}{
		{"192.168.1.1", true, true}, {"10.17.0.1", true, true}, {"100.64.0.1", false, true}, {"192.0.2.1", false, true},
		{"", false, false}, {"127.0.0.1", false, false}, {"169.254.1.1", false, false}, {"0.0.0.0", false, false}, {"224.0.0.1", false, false}, {"2001:db8::1", false, false},
	} {
		ip := net.ParseIP(tc.gate)
		if wanGatewayAllowed(ip, false) != tc.automatic || wanGatewayAllowed(ip, true) != tc.manual {
			t.Fatal(tc.gate)
		}
	}
}
