package main

import (
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Only in explicit router mode. Reads a private gateway's WAN address, never writes device settings.
var wanService = regexp.MustCompile(`^urn:schemas-upnp-org:service:WAN(IP|PPP)Connection:[12]$`)

func routerIPv4(parent context.Context, nic adapter, t http.RoundTripper) string {
	return discoverWAN(parent, nic, t, false)
}

// Once, when the user clicks the developer button. No settings file, server
// ticket, account or session is touched. Re-resolve the selected local binding.
func manualWAN(name string) string {
	nic, err := pickAdapter(name)
	if err != nil {
		return ""
	}
	t, err := boundTransport(nic.IP, nic.Index)
	if err != nil {
		return ""
	}
	defer t.CloseIdleConnections()
	return discoverWAN(context.Background(), nic, t, true)
}

// Manual mode still only contacts the selected interface's current gateway.
func wanGatewayAllowed(gate net.IP, manual bool) bool {
	return gate.To4() != nil && (gate.IsPrivate() || manual && gate.IsGlobalUnicast())
}

func discoverWAN(parent context.Context, nic adapter, t http.RoundTripper, manual bool) string {
	gate := net.ParseIP(nic.Gateway).To4()
	if !wanGatewayAllowed(gate, manual) {
		return ""
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	conn, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(nic.IP)})
	if e != nil {
		return ""
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(1600 * time.Millisecond))
	for _, host := range []string{nic.Gateway, "239.255.255.250"} {
		msg := "M-SEARCH * HTTP/1.1\r\nHOST: " + host + ":1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n\r\n"
		_, _ = conn.WriteToUDP([]byte(msg), &net.UDPAddr{IP: net.ParseIP(host), Port: 1900})
	}
	buf := make([]byte, 4096)
	for ctx.Err() == nil {
		n, peer, e := conn.ReadFromUDP(buf)
		if e != nil {
			return ""
		}
		if !peer.IP.Equal(gate) {
			continue
		}
		for _, line := range strings.Split(string(buf[:n]), "\n") {
			key, value, _ := strings.Cut(line, ":")
			if !strings.EqualFold(key, "location") {
				continue
			}
			address, e := url.Parse(strings.TrimSpace(value))
			if e != nil {
				continue
			}
			return wanAddress(ctx, t, nic.Gateway, address)
		}
	}
	return ""
}
func wanAddress(ctx context.Context, t http.RoundTripper, gate string, location *url.URL) string {
	get := func(u *url.URL, service string) ([]byte, bool) {
		if u == nil || u.Scheme != "http" || u.Hostname() != gate || u.User != nil || u.Fragment != "" {
			return nil, false
		}
		method, body := "GET", ""
		if service != "" {
			method = "POST"
			body = `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:GetExternalIPAddress xmlns:u="` + service + `"/></s:Body></s:Envelope>`
		}
		req, e := http.NewRequestWithContext(ctx, method, u.String(), strings.NewReader(body))
		if e != nil {
			return nil, false
		}
		if service != "" {
			req.Header.Set("Content-Type", "text/xml; charset=utf-8")
			req.Header.Set("SOAPAction", `"`+service+`#GetExternalIPAddress"`)
		}
		res, e := t.RoundTrip(req)
		if e != nil {
			return nil, false
		}
		defer res.Body.Close()
		data, e := io.ReadAll(io.LimitReader(res.Body, 262145))
		return data, e == nil && res.StatusCode == 200 && len(data) <= 262144
	}
	raw, ok := get(location, "")
	if !ok {
		return ""
	}
	decoder := xml.NewDecoder(strings.NewReader(string(raw)))
	for {
		token, e := decoder.Token()
		if e != nil {
			return ""
		}
		el, ok := token.(xml.StartElement)
		if !ok || el.Name.Local != "service" {
			continue
		}
		var svc struct {
			Type    string `xml:"serviceType"`
			Control string `xml:"controlURL"`
		}
		if decoder.DecodeElement(&svc, &el) != nil || !wanService.MatchString(svc.Type) {
			continue
		}
		u, e := location.Parse(strings.TrimSpace(svc.Control))
		if e != nil {
			continue
		}
		b, ok := get(u, svc.Type)
		if !ok {
			continue
		}
		var response struct {
			IP string `xml:"Body>GetExternalIPAddressResponse>NewExternalIPAddress"`
		}
		if xml.Unmarshal(b, &response) == nil {
			if ip := net.ParseIP(strings.TrimSpace(response.IP)).To4(); ip != nil && ip.IsGlobalUnicast() {
				return ip.String()
			}
		}
	}
}
