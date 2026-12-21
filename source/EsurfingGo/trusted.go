package main

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type trustedOrigin string

func endpointOrigin(u *url.URL) trustedOrigin {
	if u == nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return ""
	}
	p := u.Port()
	if p == "" {
		p = "443"
	}
	return trustedOrigin(net.JoinHostPort(strings.ToLower(u.Hostname()), p))
}
func (o trustedOrigin) allows(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && o != "" && endpointOrigin(u) == o
}
func configuredOrigin(raw string) (trustedOrigin, error) {
	u, e := url.Parse(raw)
	if e != nil || endpointOrigin(u) == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery {
		return "", errors.New("independently verified HTTPS origin required")
	}
	return endpointOrigin(u), nil
}

type originTransport struct {
	origins map[trustedOrigin]bool
	base    http.RoundTripper
}

func (t originTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !t.origins[endpointOrigin(r.URL)] || (r.Host != "" && !strings.EqualFold(r.Host, r.URL.Host)) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, errors.New("destination not trusted")
	}
	return t.base.RoundTrip(r)
}
func (t originTransport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}
func newTrustedHTTPClient(origin trustedOrigin, base *http.Transport) (*http.Client, error) {
	return trustedClientFor(base, origin)
}
func trustedClientFor(base *http.Transport, origins ...trustedOrigin) (*http.Client, error) {
	allowed := map[trustedOrigin]bool{}
	for _, origin := range origins {
		if origin != "" {
			allowed[origin] = true
		}
	}
	if len(allowed) == 0 || base == nil {
		return nil, errors.New("trusted transport required")
	}
	t := base.Clone()
	t.Proxy = nil
	if t.TLSClientConfig == nil {
		t.TLSClientConfig = &tls.Config{}
	} else {
		t.TLSClientConfig = t.TLSClientConfig.Clone()
	}
	if t.TLSClientConfig.InsecureSkipVerify || t.TLSClientConfig.ServerName != "" || t.DialTLSContext != nil || t.DialTLS != nil {
		return nil, errors.New("TLS verification must use the destination name")
	}
	if t.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.TLSClientConfig.MinVersion = tls.VersionTLS12
	}
	return &http.Client{Transport: originTransport{origins: allowed, base: t}, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
