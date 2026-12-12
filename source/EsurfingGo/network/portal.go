package network

import (
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Configured once per core process; the resolved WAN address is never cached.
var directConnection bool

func SetDirectConnection() { directConnection = true }

var portalLocalIP string
var portalAutoIP bool
var portalProbeURLs = []string{"http://connectivitycheck.platform.hicloud.com/generate_204", captiveURLBackup}

func SetPortalDiscovery(localIP string, automatic bool) {
	portalLocalIP, portalAutoIP = localIP, automatic
}

func validPortalIP(raw string) bool {
	ip := net.ParseIP(raw)
	return ip != nil && ip.To4() != nil && !ip.IsUnspecified() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsMulticast()
}

func resolvePortalEntry(client *http.Client, raw string) (string, error) {
	// Preserve the original detector's behavior for library callers.
	if portalLocalIP == "" {
		return raw, nil
	}
	entry, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	q := entry.Query()
	if q.Get("wlanacip") == "" && entry.Hostname() == "121.8.177.212" {
		q.Set("wlanacip", "119.146.175.80")
	}
	// An explicit, valid address is an intentional manual override. Never
	// replace a working manual address with a guessed redirect address.
	if validPortalIP(q.Get("wlanuserip")) {
		entry.RawQuery = q.Encode()
		return entry.String(), nil
	}
	ip := net.ParseIP(portalLocalIP)
	if directConnection && !portalAutoIP {
		q.Set("wlanuserip", portalLocalIP)
	} else if portalAutoIP && ip != nil && !ip.IsPrivate() {
		q.Set("wlanuserip", portalLocalIP)
	} else if portalAutoIP {
		// Captive redirects expose the campus-facing address, unlike Internet
		// public-IP services, which may return a second upstream NAT's address.
		for _, probeURL := range portalProbeURLs {
			found, online := probePortalIP(client, probeURL)
			if found != nil {
				q.Set("wlanuserip", found.Query().Get("wlanuserip"))
				if ac := found.Query().Get("wlanacip"); q.Get("wlanacip") == "" && validPortalIP(ac) {
					q.Set("wlanacip", ac)
				}
				break
			}
			if online {
				break
			}
		}
	}
	if q.Get("wlanuserip") == "" && ip != nil && (directConnection || !ip.IsPrivate()) {
		q.Set("wlanuserip", portalLocalIP)
	}
	if !validPortalIP(q.Get("wlanuserip")) {
		return "", fmt.Errorf("未能识别校园网出口 IP。请从学校认证页复制含 wlanuserip 的完整地址，或在认证入口填入路由器当前 WAN IP；稍后自动重试。")
	}
	entry.RawQuery = q.Encode()
	return entry.String(), nil
}

var portalRedirectRE = regexp.MustCompile(`(?i)(?:location(?:\.href)?\s*=\s*|location\.replace\s*\(\s*)["']([^"']+)["']`)

func portalAddress(raw string) *url.URL {
	u, err := url.Parse(html.UnescapeString(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil
	}
	if !validPortalIP(u.Query().Get("wlanuserip")) {
		return nil
	}
	return u
}

func probePortalIP(client *http.Client, raw string) (*url.URL, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
		if err != nil {
			return nil, false
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Cache-Control", "no-cache")
		resp, err := client.Do(req)
		if err != nil {
			return nil, false
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		resp.Body.Close()
		if resp.StatusCode == http.StatusNoContent {
			return nil, true
		}
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 400 {
			return nil, false
		}
		base := req.URL
		if resp.Request != nil && resp.Request.URL != nil {
			base = resp.Request.URL
		}
		if found := portalAddress(base.String()); found != nil {
			return found, false
		}
		if ticket := extractXMLTag(string(body), "ticket-url"); ticket != "" {
			if found := portalAddress(ticket); found != nil {
				return found, false
			}
		}
		next := resp.Header.Get("Location")
		if next == "" {
			match := portalRedirectRE.FindStringSubmatch(string(body))
			if len(match) == 2 {
				next = match[1]
			}
		}
		if next == "" {
			return nil, false
		}
		u, err := base.Parse(html.UnescapeString(strings.TrimSpace(next)))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
			return nil, false
		}
		if found := portalAddress(u.String()); found != nil {
			return found, false
		}
		raw = u.String()
	}
	return nil, false
}
