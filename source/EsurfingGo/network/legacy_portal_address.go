package network

import (
	"errors"
	"net/netip"
	"net/url"
)

func usableCampusIPv4(raw string) bool {
	ip, err := netip.ParseAddr(raw)
	return err == nil && ip.Is4() && ip.IsGlobalUnicast() && ip.String() == raw
}

// Older Lunagi used the bound IPv4 on a declared direct link, or a usable
// non-private interface address. A private LAN IP behind NAT is not a WAN IP.
func LocalCampusIPv4(raw string, direct bool) string {
	if !usableCampusIPv4(raw) {
		return ""
	}
	ip, _ := netip.ParseAddr(raw)
	shared := netip.MustParsePrefix("100.64.0.0/10")
	if !direct && (ip.IsPrivate() || shared.Contains(ip)) {
		return ""
	}
	return raw
}

// PortalWithClientIPv4 mirrors the old pre-authentication portal request;
// accepts no hostname override and will not replace a conflicting controller.
func (l LegacyHTTP) PortalWithClientIPv4(portal, ac, address string) (string, error) {
	if !l.Allows(portal) || !ValidatePortal(portal) || !usableCampusIPv4(ac) || !usableCampusIPv4(address) {
		return "", errors.New("invalid portal address input")
	}
	u, _ := url.Parse(portal)
	q, _ := url.ParseQuery(u.RawQuery)
	if got := q.Get("wlanacip"); got != "" && got != ac {
		return "", errors.New("portal controller changed")
	}
	if got := q.Get("wlanuserip"); got != "" && got != address {
		return "", errors.New("portal client address changed")
	}
	q.Set("wlanacip", ac)
	q.Set("wlanuserip", address)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
