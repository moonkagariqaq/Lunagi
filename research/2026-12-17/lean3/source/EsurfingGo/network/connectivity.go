package network

import (
	"context"
	"esurfing/utils"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

const (
	portalStartTag = "<!--//config.campus.js.chinatelecom.com"
	portalEndTag   = "//config.campus.js.chinatelecom.com-->"
)

type ConfigResult struct{ AuthURL, TicketURL, UserIP, AcIP string }

func validURL(u *url.URL) bool {
	return u != nil && u.User == nil && u.Fragment == "" && u.Hostname() != "" && u.Opaque == "" && (u.Scheme == "https" || (u.Scheme == "http" && u.Port() == "7001"))
}
func plainTicket(u *url.URL) bool {
	return validURL(u) && u.Scheme == "http" && u.EscapedPath() == "/ticket.cgi" && validPublicQuery(u)
}
func validPublicQuery(u *url.URL) bool {
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for k, v := range q {
		if (k != "wlanacip" && k != "wlanuserip") || len(v) != 1 || net.ParseIP(v[0]).To4() == nil {
			return false
		}
	}
	return true
}

// Admit only explicit portal entry points. Plain HTTP cannot feed an
// authenticated exchange. No credentials, cookies, or account queries here.
func ValidatePortal(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && validURL(u) && (u.Scheme == "https" || (u.EscapedPath() == "/index.cgi" && validPublicQuery(u)))
}
func DiscoverContext(ctx context.Context, client *http.Client, state StateProvider, raw string) (ConfigResult, error) {
	fail := fmt.Errorf("invalid or unavailable portal")
	if !ValidatePortal(raw) {
		return ConfigResult{}, fail
	}
	noRedirect := *client
	noRedirect.Jar = nil
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	entry, _ := url.Parse(raw)
	current := entry
	var redirectedPair ConfigResult
	for i := 0; i < 6; i++ {
		if !validURL(current) || entry.Scheme != current.Scheme || !strings.EqualFold(current.Host, entry.Host) || !ValidatePortal(current.String()) {
			break
		}
		req, e := http.NewRequestWithContext(ctx, "GET", current.String(), nil)
		if e != nil {
			break
		}
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept", requestAccept)
		req.Header.Set("Client-ID", state.GetClientID())
		resp, e := noRedirect.Do(req)
		if e != nil {
			break
		}
		b, e := readBounded(resp.Body, 1<<20)
		resp.Body.Close()
		if e != nil {
			break
		}
		if area := getCDCHeader(resp, "Area"); area != "" {
			state.SetArea(area)
		}
		if school := getCDCHeader(resp, "SchoolId"); school != "" {
			state.SetSchoolID(school)
		}
		if domain := getCDCHeader(resp, "Domain"); domain != "" {
			state.SetDomain(domain)
		}
		var location string
		var authenticatedRedirect bool
		switch resp.StatusCode {
		case 301, 302, 303, 307, 308:
			locations := resp.Header.Values("Location")
			if len(locations) != 1 {
				return ConfigResult{}, fail
			}
			location = locations[0]
			authenticatedRedirect = current.Scheme == "https" && resp.TLS != nil && len(resp.TLS.VerifiedChains) != 0
		case 200:
			content := string(b)
			config := utils.ExtractBetweenTags(content, portalStartTag, portalEndTag)
			if config != "" {
				if strings.Count(content, portalStartTag) != 1 || strings.Count(content, portalEndTag) != 1 {
					break
				}
				result, err := parseConfig(config, entry)
				if err != nil {
					return ConfigResult{}, err
				}
				// A matching address pair explicitly supplied in a verified
				// same-origin redirect can fill a missing field, not replace it.
				if redirectedPair.AcIP == result.AcIP && redirectedPair.UserIP != "" {
					if result.UserIP != "" && result.UserIP != redirectedPair.UserIP {
						return ConfigResult{}, fail
					}
					result.UserIP = redirectedPair.UserIP
				}
				return result, nil
			}
			location = extractJSRedirect(content)
		}
		if location == "" {
			break
		}
		next, e := current.Parse(location)
		if e != nil {
			break
		}
		if authenticatedRedirect && next.Scheme == "https" && strings.EqualFold(next.Host, entry.Host) && ValidatePortal(next.String()) {
			// Parse Location itself so it cannot inherit caller-controlled
			// fields from the original request URL.
			ref, err := url.Parse(location)
			if err == nil {
				ac, user := portalAddresses(ref.RawQuery)
				if user != "" {
					pair := ConfigResult{AcIP: ac, UserIP: user}
					if redirectedPair.UserIP != "" && pair != redirectedPair {
						return ConfigResult{}, fail
					}
					redirectedPair = pair
				}
			}
		}
		current = next
	}
	return ConfigResult{}, fail
}

// Provider redirects may omit the client IP only when the caller can
// verify it independently; other callers require both the controller and client.
func portalAddresses(raw string) (ac, user string) {
	q, err := url.ParseQuery(raw)
	ac, user = q.Get("wlanacip"), q.Get("wlanuserip")
	if err != nil || len(q["wlanacip"]) != 1 || !usableCampusIPv4(ac) ||
		q.Has("wlanuserip") && (len(q["wlanuserip"]) != 1 || !usableCampusIPv4(user)) {
		return "", ""
	}
	return ac, user
}
func parseConfig(body string, entry *url.URL) (ConfigResult, error) {
	invalid := fmt.Errorf("invalid portal configuration")
	result := ConfigResult{AuthURL: portalField(body, "auth-url"), TicketURL: portalField(body, "ticket-url")}
	u, e := url.Parse(result.TicketURL)
	if e != nil || !validURL(u) || entry.Scheme != u.Scheme {
		return ConfigResult{}, invalid
	}
	if entry.Scheme == "http" && (!plainTicket(u) || !strings.EqualFold(u.Host, entry.Host)) {
		return ConfigResult{}, invalid
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil || len(q["wlanacip"]) != 1 || len(q["wlanuserip"]) > 1 {
		return ConfigResult{}, invalid
	}
	result.AcIP = q.Get("wlanacip")
	result.UserIP = q.Get("wlanuserip")
	// Wuyi has returned a valid negotiation with just wlanacip.
	// Do not invent wlanuserip or substitute the local adapter address.
	if net.ParseIP(result.AcIP).To4() == nil || (q.Has("wlanuserip") && net.ParseIP(result.UserIP).To4() == nil) {
		return ConfigResult{}, invalid
	}
	return result, nil
}

func portalField(body, tag string) string {
	start, end := "<"+tag+">", "</"+tag+">"
	if strings.Count(body, start) != 1 || strings.Count(body, end) != 1 {
		return ""
	}
	raw := strings.TrimSpace(utils.ExtractBetweenTags(body, start, end))
	if strings.HasPrefix(raw, "<![CDATA[") && strings.HasSuffix(raw, "]]>") && strings.Count(raw, "]]>") == 1 {
		return raw[9 : len(raw)-3]
	}
	if strings.ContainsAny(raw, "<>") {
		return ""
	}
	// Decode once only, never alter CDATA or already percent-escaped octets.
	return strings.NewReplacer("&amp;", "&", "&#38;", "&", "&#x26;", "&").Replace(raw)
}

// extractJSRedirect extracts a JavaScript redirect URL from HTML content.
func extractJSRedirect(content string) string {
	patterns := []string{
		`location.href="`,
		`location.replace("`,
		`window.location="`,
		`window.location.href="`,
	}
	for _, pat := range patterns {
		idx := strings.Index(content, pat)
		if idx == -1 {
			continue
		}
		start := idx + len(pat)
		end := strings.Index(content[start:], `"`)
		if end > 0 {
			return content[start : start+end]
		}
	}
	return ""
}

// getCDCHeader extracts a CDC header value, checking both "CDC-Name" and "Name" variants.
func getCDCHeader(resp *http.Response, name string) string {
	if v := resp.Header.Get("CDC-" + name); v != "" {
		return v
	}
	return resp.Header.Get(name)
}
