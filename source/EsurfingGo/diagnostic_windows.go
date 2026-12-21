package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"net"
	"sort"
	"strings"
	"time"
	"unsafe"
)

// Called on the existing IPv4-interface notification in the existing actor;
// this is a local OS snapshot, not the driver timestamp and not WAN telemetry.
func sampleInterface(idx uint32) {
	d := observer.Load()
	if d == nil || idx == 0 {
		return
	}
	row := windows.MibIfRow2{InterfaceIndex: idx}
	if windows.GetIfEntry2Ex(2, &row) == nil && row.Type == windows.IF_TYPE_ETHERNET_CSMACD && row.InterfaceAndOperStatusFlags&1 != 0 {
		d.media(int(idx), row.MediaConnectState, time.Now())
	}
	var tab *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_INET, &tab) != nil || tab == nil {
		return
	}
	defer windows.FreeMibTable(unsafe.Pointer(tab))
	routes := []string{}
	for _, r := range tab.Rows() {
		if r.InterfaceIndex == idx && r.DestinationPrefix.PrefixLength == 0 {
			routes = append(routes, fmt.Sprintf("%s/%d", d.address(net.IP((*windows.RawSockaddrInet4)(unsafe.Pointer(&r.NextHop)).Addr[:]).String()), r.Metric))
		}
	}
	sort.Strings(routes)
	if len(routes) > 4 {
		routes = routes[:4]
	}
	d.change(fmt.Sprintf("default_route_snapshot if=%d", idx), fmt.Sprintf("available=%t gateways_metrics=%s", len(routes) > 0, strings.Join(routes, ",")))
}
