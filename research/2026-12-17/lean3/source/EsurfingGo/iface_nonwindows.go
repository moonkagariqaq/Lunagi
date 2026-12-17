//go:build !windows

package main

import (
	"net"
	"syscall"
)

func interfaceControl(int) func(string, string, syscall.RawConn) error { return nil }

// No real system login on non-Windows test computers.
func pickAdapter(string) (adapter, error) { return adapter{}, errLink }

// Loopback tests can check an existing interface; pickAdapter stays disabled.
func bindingFor(name string) (adapter, error) {
	i, err := net.InterfaceByName(name)
	if err != nil || i.Flags&net.FlagUp == 0 {
		return adapter{}, errLink
	}
	addrs, err := i.Addrs()
	if err != nil {
		return adapter{}, err
	}
	a := adapter{Name: name, Index: i.Index}
	for _, addr := range addrs {
		ip, _, err := net.ParseCIDR(addr.String())
		a.considerIP(ip, err == nil)
	}
	if a.IP == "" {
		return adapter{}, errLink
	}
	return a, nil
}
