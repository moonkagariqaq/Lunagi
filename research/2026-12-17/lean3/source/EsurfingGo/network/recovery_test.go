package network

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type slowFirst struct{}

func (slowFirst) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	if r.URL.Host == "connectivitycheck.platform.hicloud.com" {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"http://example.org/?wlanacip=192.0.2.1&wlanuserip=192.0.2.2"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}
func TestPortalWithStalledPrimary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	entry, _ := url.Parse(signIn)
	q := PortalQuery(ctx, slowFirst{}, entry).Query
	if q != "" {
		t.Fatal("uncorroborated landing page retired a session")
	}
}
