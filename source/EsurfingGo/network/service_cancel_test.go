package network

import (
	"context"
	"net/http"
	"testing"
	"time"
)

type cancelTransport func(*http.Request) (*http.Response, error)

func (r cancelTransport) RoundTrip(q *http.Request) (*http.Response, error) { return r(q) }

func TestServiceCancelsPendingRequests(t *testing.T) {
	for name, call := range map[string]func(context.Context, *http.Client) error{
		"portal": func(ctx context.Context, c *http.Client) error {
			_, err := DiscoverContext(ctx, c, &testState{}, "https://auth.example.test/portal")
			return err
		},
		"negotiate": func(ctx context.Context, c *http.Client) error {
			_, err := PostRawContext(ctx, c, "https://auth.example.test/ticket.cgi", &testState{})
			return err
		},
		"session": func(ctx context.Context, c *http.Client) error {
			_, err := PostContext(ctx, c, "https://auth.example.test/session", "fixture", &testState{})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			started := make(chan struct{}, 1)
			release := make(chan struct{})
			defer close(release)
			c := &http.Client{Transport: cancelTransport(func(r *http.Request) (*http.Response, error) {
				started <- struct{}{}
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-release:
					return nil, context.DeadlineExceeded
				}
			})}
			done := make(chan error, 1)
			go func() { done <- call(ctx, c) }()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("request did not start")
			}
			cancel()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("cancelled request reported success")
				}
			case <-time.After(time.Second):
				t.Fatal("outbound request ignored service cancellation")
			}
		})
	}
}
