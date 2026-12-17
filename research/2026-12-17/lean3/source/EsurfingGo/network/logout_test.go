package network

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestEmptyLogoutBoundary(t *testing.T) {
	for _, x := range []struct {
		status int
		codes  []string
		ok     bool
	}{
		{200, []string{"0"}, true}, {200, nil, false}, {200, []string{"1"}, false}, {200, []string{"0", "0"}, false}, {204, []string{"0"}, false}, {500, []string{"0"}, false}, {200, []string{"00"}, false}} {
		_, err := new(AuthResponseError).read(&http.Response{StatusCode: x.status, Header: http.Header{"Error-Code": x.codes}, Body: io.NopCloser(strings.NewReader(""))}, 128, false)
		d, ok := err.(*AuthResponseError)
		if !ok || d.EmptySuccess != x.ok {
			t.Fatalf("unexpected result for %v", x)
		}
	}
}

func TestConflictingHeaders(t *testing.T) {
	for _, body := range []string{"", "encrypted"} {
		_, err := new(AuthResponseError).read(&http.Response{StatusCode: 200, Header: http.Header{"Error-Code": {"0", "102"}}, Body: io.NopCloser(strings.NewReader(body))}, 128, false)
		d, ok := err.(*AuthResponseError)
		if !ok || d.EmptySuccess || d.BusinessCode != nil || d.Reason != "ambiguous_header" {
			t.Fatal(err)
		}
	}
}
