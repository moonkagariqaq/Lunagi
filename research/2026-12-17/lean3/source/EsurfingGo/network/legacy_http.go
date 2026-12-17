package network

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// LegacyHTTP fences traffic to an explicitly selected IPv4 address. This
// prevents destination drift, NOT impersonation by a party on the path.
type LegacyHTTP struct{ authority string }

func ParseLegacyHTTP(raw string) (LegacyHTTP, error) {
	u, err := url.Parse(raw)
	if err != nil || !legacyURL(u) || (u.Path != "" && u.Path != "/") || u.ForceQuery || u.RawQuery != "" {
		return LegacyHTTP{}, errors.New("legacy HTTP requires an explicit IPv4 origin on port 7001")
	}
	return LegacyHTTP{authority: u.Host}, nil
}
func legacyURL(u *url.URL) bool {
	if u == nil || u.Scheme != "http" || u.Port() != "7001" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	a, err := netip.ParseAddr(u.Hostname())
	return err == nil && a.Is4() && a.IsGlobalUnicast() && u.Host == a.String()+":7001"
}
func (l LegacyHTTP) Enabled() bool { return l.authority != "" }
func (l LegacyHTTP) Allows(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && legacyURL(u) && l.Enabled() && u.Host == l.authority
}

// PortalAddressFor accepts an address already supplied by the operator/user
// in the exact portal URL. It never guesses an address from the local adapter.
func (l LegacyHTTP) PortalAddressFor(portal, accessController string) string {
	if !l.Allows(portal) {
		return ""
	}
	u, _ := url.Parse(portal)
	ac, user := portalAddresses(u.RawQuery)
	if ac != accessController {
		return ""
	}
	return user
}

type legacyTransport struct {
	mode LegacyHTTP
	next *http.Transport
}

func (t legacyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !t.mode.Allows(req.URL.String()) || (req.Host != "" && req.Host != t.mode.authority) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, errors.New("legacy HTTP destination not approved")
	}
	return t.next.RoundTrip(req)
}
func (t legacyTransport) CloseIdleConnections() { t.next.CloseIdleConnections() }

func (l LegacyHTTP) Client(base *http.Transport) (*http.Client, error) {
	if !l.Enabled() || base == nil {
		return nil, errors.New("missing legacy HTTP authority")
	}
	t := base.Clone()
	t.Proxy = nil
	return &http.Client{Transport: legacyTransport{l, t}, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
func (l LegacyHTTP) Post(ctx context.Context, c *http.Client, endpoint, encrypted string, state StateProvider) (string, error) {
	transport, ok := c.Transport.(legacyTransport)
	if !ok || transport.mode != l || !l.Allows(endpoint) || state.GetAlgoID() == InitialID {
		return "", errors.New("legacy HTTP request refused")
	}
	body, err := post(ctx, c, endpoint, encrypted, state, false, l)
	return string(body), err
}
