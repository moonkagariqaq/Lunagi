package network

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"time"
)

const (
	userAgent     = "CCTP/WinSVR5/1068"
	requestAccept = "text/html,text/xml,application/xhtml+xml,application/x-javascript,*/*"
)

// StateProvider provides the global state values needed for requests.
type StateProvider interface {
	GetClientID() string
	GetAlgoID() string
	GetSchoolID() string
	GetDomain() string
	GetArea() string
	SetArea(string)
	SetSchoolID(string)
	SetDomain(string)
}

// redirectInterceptor is an http.RoundTripper that handles redirects with custom headers.
type redirectInterceptor struct {
	inner    http.RoundTripper
	state    StateProvider
	maxRedir int
}

func (r *redirectInterceptor) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.inner.RoundTrip(req)
	if err != nil {
		return resp, err
	}

	redirectCount := 0
	for isRedirect(resp.StatusCode) && redirectCount < r.maxRedir {
		redirectCount++

		location := resp.Header.Get("Location")
		if location == "" {
			break
		}

		nextURL, err := req.URL.Parse(location)
		if err != nil {
			resp.Body.Close()
			return nil, err
		}

		// Never replay a sensitive request to a different authority.
		sensitive := req.Method != http.MethodGet || req.Body != nil ||
			req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != ""
		if nextURL.User != nil || (req.URL.Scheme == "https" && nextURL.Scheme != "https") ||
			(sensitive && (req.URL.Scheme != nextURL.Scheme || req.URL.Host != nextURL.Host)) {
			resp.Body.Close()
			return nil, fmt.Errorf("untrusted redirect blocked")
		}

		// Extract routing headers (check both CDC-* and plain variants)
		area := getCDCHeader(resp, "Area")
		if area != "" {
			r.state.SetArea(area)
		}
		schoolID := getCDCHeader(resp, "SchoolId")
		if schoolID != "" {
			r.state.SetSchoolID(schoolID)
		}
		domain := getCDCHeader(resp, "Domain")
		if domain != "" {
			r.state.SetDomain(domain)
		}

		// Close old response body
		resp.Body.Close()

		var newBody io.ReadCloser
		if req.Body != nil {
			newBody, err = cloneRequestBody(req)
			if err != nil {
				return nil, err
			}
		}

		newReq, err := http.NewRequestWithContext(req.Context(), req.Method, nextURL.String(), newBody)
		if err != nil {
			if newBody != nil {
				newBody.Close()
			}
			return nil, err
		}
		newReq.GetBody = req.GetBody
		newReq.ContentLength = req.ContentLength
		// Copy headers
		for k, v := range req.Header {
			newReq.Header[k] = v
		}
		// Add routing headers if not present
		if r.state.GetSchoolID() != "" && newReq.Header.Get("CDC-SchoolId") == "" {
			newReq.Header.Set("CDC-SchoolId", r.state.GetSchoolID())
		}
		if r.state.GetDomain() != "" && newReq.Header.Get("CDC-Domain") == "" {
			newReq.Header.Set("CDC-Domain", r.state.GetDomain())
		}
		if r.state.GetArea() != "" && newReq.Header.Get("CDC-Area") == "" {
			newReq.Header.Set("CDC-Area", r.state.GetArea())
		}

		newReq.Close = true

		resp, err = r.inner.RoundTrip(newReq)
		if err != nil {
			return nil, err
		}
		req = newReq
	}
	return resp, nil
}

// cloneRequestBody creates a fresh body reader for redirected requests.
func cloneRequestBody(req *http.Request) (io.ReadCloser, error) {
	if req.Body == nil {
		return nil, nil
	}
	if req.GetBody != nil {
		return req.GetBody()
	}

	buf, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}

	req.Body = io.NopCloser(bytes.NewReader(buf))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(buf)), nil
	}
	req.ContentLength = int64(len(buf))
	return req.GetBody()
}

func isRedirect(code int) bool {
	return code == 301 || code == 302 || code == 303 || code == 307 || code == 308
}

// NewHTTPClient creates a configured HTTP client with redirect handling.
// An optional baseTransport can be provided to override the default transport
// (e.g., a transport bound to a specific network interface).
func NewHTTPClient(state StateProvider, baseTransport ...http.RoundTripper) *http.Client {
	inner := http.RoundTripper(http.DefaultTransport)
	if len(baseTransport) > 0 && baseTransport[0] != nil {
		inner = baseTransport[0]
	}
	transport := &redirectInterceptor{
		inner:    inner,
		state:    state,
		maxRedir: 5,
	}
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
		Jar:       jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Post sends a POST request with authentication headers.
func Post(client *http.Client, url, data string, state StateProvider, extraHeaders map[string]string) (string, error) {
	req, err := http.NewRequest("POST", url, strings.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", requestAccept)
	req.Close = true
	// MD5 checksum
	hash := md5.Sum([]byte(data))
	req.Header.Set("CDC-Checksum", hex.EncodeToString(hash[:]))
	req.Header.Set("Client-ID", state.GetClientID())
	req.Header.Set("Algo-ID", state.GetAlgoID())

	if v := state.GetSchoolID(); v != "" {
		req.Header.Set("CDC-SchoolId", v)
	}
	if v := state.GetDomain(); v != "" {
		req.Header.Set("CDC-Domain", v)
	}
	if v := state.GetArea(); v != "" {
		req.Header.Set("CDC-Area", v)
	}

	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if len(body) == 0 {
		if code, err := strconv.Atoi(resp.Header.Get("Error-Code")); err == nil {
			return "", fmt.Errorf("HTTP %d; server-code %d", resp.StatusCode, code)
		}
		return "", fmt.Errorf("HTTP %d; empty response", resp.StatusCode)
	}

	return string(body), nil
}

// PostRaw sends a POST request and returns raw bytes (for binary responses like ZSM).
func PostRaw(client *http.Client, url, data string, state StateProvider) ([]byte, error) {
	req, err := http.NewRequest("POST", url, strings.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", requestAccept)
	req.Close = true
	hash := md5.Sum([]byte(data))
	req.Header.Set("CDC-Checksum", hex.EncodeToString(hash[:]))
	req.Header.Set("Client-ID", state.GetClientID())
	req.Header.Set("Algo-ID", state.GetAlgoID())

	if v := state.GetSchoolID(); v != "" {
		req.Header.Set("CDC-SchoolId", v)
	}
	if v := state.GetDomain(); v != "" {
		req.Header.Set("CDC-Domain", v)
	}
	if v := state.GetArea(); v != "" {
		req.Header.Set("CDC-Area", v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	return body, nil
}
