package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"math/bits"
	"strings"
	"syscall"
	"unsafe"
)

// IP_UNICAST_IF chooses the physical egress even when TUN routes exist.
func interfaceControl(index int) func(string, string, syscall.RawConn) error {
	return func(network, address string, conn syscall.RawConn) error {
		var sockErr error
		err := conn.Control(func(fd uintptr) {
			sockErr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, 31, int(bits.ReverseBytes32(uint32(index))))
		})
		if err != nil {
			return err
		}
		return sockErr
	}
}

// Preserve the physical-Ethernet preference. A missing explicitly selected
// adapter never silently falls through to a different route.
func pickAdapter(name string) (adapter, error) {
	size := uint32(15000)
	var buf []byte
	var a *windows.IpAdapterAddresses
	for {
		if size > 4<<20 {
			return adapter{}, errLink
		}
		buf = make([]byte, size)
		a = (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS|windows.GAA_FLAG_INCLUDE_ALL_INTERFACES, 0, a, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return adapter{}, err
		}
		break
	}
	var wired, other adapter
	hasEthernet := false
	for ; a != nil; a = a.Next {
		n := windows.UTF16PtrToString(a.FriendlyName)
		ethernet := a.IfType == windows.IF_TYPE_ETHERNET_CSMACD
		if n == "以太网" && ethernet {
			hasEthernet = true
		}
		if (name != "" && name != n) || a.OperStatus != windows.IfOperStatusUp || a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK || a.IfType == windows.IF_TYPE_TUNNEL {
			continue
		}
		lower := strings.ToLower(n + " " + windows.UTF16PtrToString(a.Description))
		skip := false
		for _, pattern := range []string{"wintun", "mihomo", "clash", "wi-fi direct", "virtual", "虚拟", "meta", "tap-windows"} {
			if strings.Contains(lower, pattern) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		selected := adapter{Name: n, Index: int(a.IfIndex)}
		for ip := a.FirstUnicastAddress; ip != nil; ip = ip.Next {
			selected.considerIP(ip.Address.IP(), ip.DadState == windows.IpDadStatePreferred)
		}
		if selected.Index <= 0 || selected.IP == "" {
			continue
		}
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			if gateway := g.Address.IP().To4(); gateway != nil {
				selected.Gateway = gateway.String()
				break
			}
		}
		if d := observer.Load(); d != nil {
			dns := "none"
			for n := a.FirstDnsServerAddress; n != nil; n = n.Next {
				if ip := n.Address.IP().To4(); ip != nil {
					dns = d.address(ip.String())
					break
				}
			}
			d.change(fmt.Sprintf("adapter_eligible if=%d", selected.Index), fmt.Sprintf("oper=%d ipv4=%s gateway=%s configured_dns=%s", a.OperStatus, d.address(selected.IP), d.address(selected.Gateway), dns))
		}
		if name != "" || (ethernet && n == "以太网") {
			return selected, nil
		}
		if ethernet && wired.Index == 0 {
			wired = selected
		} else if other.Index == 0 {
			other = selected
		}
	}
	if wired.Index != 0 {
		return wired, nil
	}
	if !hasEthernet && other.Index != 0 {
		return other, nil
	}
	return adapter{}, errLink
}

func bindingFor(name string) (adapter, error) { return pickAdapter(name) }
