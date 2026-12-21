package network

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	UserAgent     = "CCTP/WinSVR5/1068"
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

// The only HTTP POST admitted without an explicit LegacyHTTP configuration.
// Neither its result nor CDC headers establish trust.
const InitialID = "00000000-0000-0000-0000-000000000000"

func PostRawContext(ctx context.Context, client *http.Client, endpoint string, state StateProvider) ([]byte, error) {
	if state.GetAlgoID() != InitialID {
		return nil, fmt.Errorf("invalid initial state")
	}
	return post(ctx, client, endpoint, InitialID, state, true, LegacyHTTP{})
}

func PostContext(ctx context.Context, client *http.Client, endpoint, data string, state StateProvider) (string, error) {
	b, err := post(ctx, client, endpoint, data, state, false, LegacyHTTP{})
	return string(b), err
}
func post(ctx context.Context, client *http.Client, endpoint, data string, state StateProvider, initial bool, legacy LegacyHTTP) ([]byte, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.User != nil || u.Hostname() == "" || u.Fragment != "" || data == "" || (u.Scheme != "https" && !(initial && data == InitialID && plainTicket(u)) && !legacy.Allows(endpoint)) {
		return nil, fmt.Errorf("request refused")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid request")
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", requestAccept)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Legacy wire checksum, not a server authenticator.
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

	noRedirect := *client
	noRedirect.Jar = nil
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := noRedirect.Do(req)
	if err != nil {
		reason := "transport_failed"
		var ne net.Error
		switch {
		case errors.Is(err, context.Canceled):
			reason = "cancelled"
		case errors.As(err, &ne) && ne.Timeout():
			reason = "timeout"
		case errors.Is(err, io.EOF):
			reason = "connection_closed"
		}
		return nil, &AuthResponseError{Reason: reason}
	}
	defer resp.Body.Close()
	lim := int64(2 << 20)
	if initial {
		lim = 8 << 20
	}
	info, _ := ctx.Value(traceKey{}).(*AuthResponseError)
	if info == nil {
		info = new(AuthResponseError)
	}
	return info.read(resp, lim, initial)
}
func readBounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("response read failed")
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("response too large")
	}
	return b, nil
}

type traceKey struct{}

func TraceResponse(ctx context.Context, d *AuthResponseError) context.Context {
	return context.WithValue(ctx, traceKey{}, d)
}

type AuthResponseError struct {
	EmptySuccess bool
	BodyBytes    int
	XMLCode      *int
	Cause        error
	Status       int
	BusinessCode *int
	Reason       string
}

func (e *AuthResponseError) Unwrap() error { return e.Cause }
func (e *AuthResponseError) Error() string { return e.Reason }
func (info *AuthResponseError) read(resp *http.Response, limit int64, initial bool) ([]byte, error) {
	*info = AuthResponseError{Status: resp.StatusCode}
	if code, e := strconv.Atoi(resp.Header.Get("Error-Code")); e == nil && code >= 0 && code <= 99999 {
		info.BusinessCode = &code
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		info.Reason = "http_status"
		return nil, info
	}
	b, e := readBounded(resp.Body, limit)
	if e != nil {
		info.Reason = "body_read_failed"
		return nil, info
	}
	info.BodyBytes = len(b)
	codes := resp.Header.Values("Error-Code")
	if len(codes) > 1 {
		info.BusinessCode = nil
		info.Reason = "ambiguous_header"
		return nil, info
	}
	if len(b) == 0 {
		// An explicit but malformed/oversized failure header must never
		// look like a missing code and enter implicit confirmation.
		if len(codes) == 1 && codes[0] != "0" && (info.BusinessCode == nil || *info.BusinessCode == 0) {
			info.Reason = "ambiguous_header"
			return nil, info
		}
		info.EmptySuccess = resp.StatusCode == 200 && len(codes) == 1 && codes[0] == "0"
		info.Reason = "empty_body"
		return nil, info
	}

	if len(codes) == 1 && codes[0] != "0" && !(initial && codes[0] == "200") {
		info.Reason = "server_rejected"
		return nil, info
	}
	return b, nil
}
