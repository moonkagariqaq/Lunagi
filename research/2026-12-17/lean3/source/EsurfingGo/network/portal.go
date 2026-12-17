package network

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

const (
	PrimaryHost = "connectivitycheck.platform.hicloud.com"
	BackupHost  = "wifi.vivo.com.cn"
)

var monitorTargets = [...]string{"http://" + PrimaryHost + "/generate_204", "http://" + BackupHost + "/generate_204"}

// Location is compared locally and never becomes a request destination.
// A missing response can supply no evidence. A bad response vetoes login.
type httpHint struct {
	ac, user, page, invalid, failure string
	public                           bool
}

// Diagnostics only: never log raw errors (they may contain IPs or names).
func discoveryFailure(err error, phase uint32) string {
	var dns *net.DNSError
	var op *net.OpError
	var n net.Error
	switch {
	case errors.As(err, &dns):
		return "DNS失败"
	case errors.As(err, &op) && op.Op == "dial":
		if !op.Timeout() {
			return "建连失败"
		}
		return "建连超时"
	case errors.As(err, &n) && n.Timeout():
		return [...]string{"超时", "解析超时", "建连超时", "写入阶段超时", "等响应超时"}[phase]
	default:
		return "传输失败"
	}
}

func probeHTTP(ctx context.Context, transport http.RoundTripper, target string) httpHint {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil || transport == nil {
		return httpHint{invalid: "请求无效"}
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Cache-Control", "no-cache")
	// Read just the first response, including malformed Location fields that
	// http.Client.Do would otherwise report as transport errors.
	// RoundTrip can return the shared deadline before the resolver or
	// dialer returns its own error. Report only the last observed phase.
	var phase atomic.Uint32
	trace := &httptrace.ClientTrace{
		DNSStart:     func(httptrace.DNSStartInfo) { phase.Store(1) },
		ConnectStart: func(string, string) { phase.Store(2) },
		GotConn:      func(httptrace.GotConnInfo) { phase.Store(3) },
		WroteRequest: func(w httptrace.WroteRequestInfo) {
			if w.Err == nil {
				phase.Store(4)
			}
		},
	}
	resp, err := transport.RoundTrip(req.WithContext(httptrace.WithClientTrace(ctx, trace)))
	if err != nil {
		return httpHint{failure: discoveryFailure(err, phase.Load())}
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return httpHint{public: true}
	}
	if resp.StatusCode != http.StatusFound {
		return httpHint{invalid: "非门户响应"}
	}
	locs := resp.Header.Values("Location")
	if len(locs) != 1 || len(locs[0]) > 2048 {
		return httpHint{invalid: "重定向无效"}
	}
	loc, err := url.Parse(locs[0])
	if err != nil || loc.User != nil || loc.Fragment != "" || loc.Hostname() == "" || (loc.Scheme != "http" && loc.Scheme != "https") {
		return httpHint{invalid: "重定向无效"}
	}
	ac, user := portalAddresses(loc.RawQuery)
	if ac == "" {
		return httpHint{invalid: "地址无效"}
	}
	loc.RawQuery, loc.ForceQuery = "", false
	return httpHint{ac: ac, user: user, page: loc.String()}
}

// Only address parameters leave discovery. Detail is a fixed log label.
type PortalEvidence struct {
	Query, Detail       string
	Public, RequireEcho bool
	// Scheduling hint only: both untouched public checks failed during DNS.
	DNSUnavailable bool
}

func (h httpHint) dnsBlocked() bool { return h.failure == "DNS失败" || h.failure == "解析超时" }
func (p PortalEvidence) Complete() bool {
	return !p.Public && strings.Contains(p.Query, "&wlanuserip=")
}

// A primary 204 is sufficient to suppress submission. Otherwise retain
// the second route's veto: a redirect can conflict with a late 204. Hedge
// a slow primary inside the same four-second budget; never follow Location.
func PortalQuery(parent context.Context, transport http.RoundTripper, entry *url.URL) PortalEvidence {
	if entry == nil || parent.Err() != nil {
		return PortalEvidence{}
	}
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	var samples [2]httpHint
	var online bool
	Hedge(parent, 150*time.Millisecond, len(monitorTargets), func(i int) httpHint {
		return probeHTTP(ctx, transport, monitorTargets[i])
	}, func(i int, h httpHint) bool {
		samples[i], online = h, h.public
		return online
	})
	if parent.Err() != nil {
		return PortalEvidence{}
	}
	if online {
		return PortalEvidence{Public: true, Detail: "公网204"}
	}
	a, b := samples[0], samples[1]
	if why := cmp.Or(a.invalid, b.invalid); why != "" {
		return PortalEvidence{Detail: why}
	}
	// Prefer the most complete single observation; never splice addresses.
	if a.ac == "" || a.user == "" && b.user != "" {
		a, b = b, a
	}
	alias := a.page != entry.String()
	label := "双路门户"
	switch {
	case a.ac == "":
		return PortalEvidence{Detail: "无响应(" + a.failure + "、" + b.failure + ")", DNSUnavailable: a.dnsBlocked() && b.dnsBlocked()}
	case b.ac != "" && (a.page != b.page || a.ac != b.ac || b.user != "" && b.user != a.user):
		return PortalEvidence{Detail: "入口或地址冲突"}
	case alias:
		// An alias is only a hint; two complete, consistent observations,
		// plus the configured endpoint echo, are required.
		label = "双路展示页"
		if b.user == "" {
			label = "展示页缺少佐证"
			if b.failure != "" {
				label += "(" + b.failure + ")"
			}
			return PortalEvidence{Detail: label}
		}
	case b.ac == "":
		label = "单路门户"
	case b.user != a.user:
		label = "同控制器互补"
	}
	query := url.Values{"wlanacip": {a.ac}}
	if a.user != "" {
		query.Set("wlanuserip", a.user)
	}
	return PortalEvidence{Query: query.Encode(), Detail: label, RequireEcho: alias}
}
