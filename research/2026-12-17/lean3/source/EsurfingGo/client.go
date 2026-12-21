package main

import (
	"context"
	"errors"

	"esurfing/network"
	"esurfing/utils"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// xmlEscape escapes special XML characters in user input.
var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;")

func xmlEscape(s string) string {
	return xmlEscaper.Replace(s)
}

type Client struct {
	termLocation         string
	confirmLegacy        func() bool
	inferred             bool
	states               authState
	session              Session
	httpClient           *http.Client
	origin               trustedOrigin
	legacy               network.LegacyHTTP
	requireAddressEcho   bool // A different landing page cannot fill in a missing portal address.
	resolveLegacyAddress func(context.Context, string) (address, source string)
	keepURL, termURL     string
	keepRetry            time.Duration
}
type Options struct {
	LoginUser     string `json:"user"`
	LoginPassword string `json:"password"`
	SMSCode       string `json:"code"`
}

func (c *Client) approvedEndpoint(raw string) bool {
	if c.legacy.Enabled() {
		return c.legacy.Allows(raw)
	}
	return c.origin.allows(raw)
}

func (c *Client) post(ctx context.Context, endpoint, encrypted string) (string, error) {
	if c.legacy.Enabled() {
		return c.legacy.Post(ctx, c.httpClient, endpoint, encrypted, &c.states)
	}
	return network.PostContext(ctx, c.httpClient, endpoint, encrypted, &c.states)
}

func (c *Client) resetSession() {
	c.states = authState{algoID: network.InitialID}
	c.session.Free()
	c.termLocation = ""
	c.inferred = false
	c.keepURL, c.termURL, c.keepRetry = "", "", 0
}

func (c *Client) finishLogin(ctx context.Context, stillBound func() bool, e error) error {
	if e != nil {
		var response *network.AuthResponseError
		if errors.Is(e, errLoginRejected) || (errors.As(e, &response) && response.Status == 200 && response.BusinessCode != nil && *response.BusinessCode != 0) {
			return failure("login", "server_rejected", e)
		}
		if errors.Is(e, errSessionEndpoint) {
			return failure("login", "session_endpoint_unapproved", e)
		}
		if !c.canVerifySession(e) || !stillBound() || !c.confirmLegacy() {
			return failure("login", "unconfirmed", e)
		}

		if !stillBound() {
			return failure("binding", "changed", nil)
		}
		if c.keepURL == "" {
			c.keepURL = c.states.AuthURL
		}
		if !c.approvedEndpoint(c.keepURL) {
			return failure("login", "session_endpoint_unapproved", e)
		}

		if err := c.heartbeat(ctx, c.states.ticket); err != nil {
			return failure("heartbeat", "online_session_unconfirmed", err)
		}
		c.inferred = true

	}
	c.states.logged = true
	return nil
}

var errLoginRejected = errors.New("login rejected")
var errSessionEndpoint = errors.New("session endpoint unapproved")

func (c *Client) login(ctx context.Context, opts Options) error {
	code := opts.SMSCode
	verify := ""
	if strings.TrimSpace(code) != "" {
		verify = "<code>" + xmlEscape(code) + "</code>"
	}

	payload := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<request>
    <user-agent>`+network.UserAgent+`</user-agent>
    <client-id>%s</client-id>
    <ticket>%s</ticket>
    <local-time>%s</local-time>
    <userid>%s</userid>
    <passwd>%s</passwd>
    %s
</request>`,
		c.states.clientID,
		xmlEscape(c.states.ticket),
		utils.GetTime(),
		xmlEscape(opts.LoginUser),
		xmlEscape(opts.LoginPassword),
		verify,
	)

	d := &network.AuthResponseError{}
	fail := func(reason string, cause error) error { d.Reason = reason; d.Cause = cause; return d }
	encrypted, err := c.session.Encrypt(payload)
	if err != nil {
		return fail("encrypt_failed", nil)
	}
	data, err := c.post(network.TraceResponse(ctx, d), c.states.AuthURL, encrypted)
	if err != nil {
		var response *network.AuthResponseError
		if errors.As(err, &response) {
			return err
		}
		return fail("post_refused", nil)
	}
	decrypted, err := c.session.Decrypt(strings.TrimSpace(data))
	if err != nil {
		return fail("decrypt_failed", nil)
	}
	reply, e := parseReply(strings.TrimPrefix(decrypted, "\uFEFF"))
	if e != nil {
		return fail("invalid_xml", nil)
	}
	if n, err := strconv.Atoi(reply.Code); err == nil && n >= 0 && n <= 99999 {
		d.XMLCode = &n
	}
	if reply.Code != "" && reply.Code != "0" {
		return fail("xml_rejected", errLoginRejected)
	}
	// Follow the C client's session pinning rule. Never contact a
	// different node advertised by an unauthenticated login response.
	pinnedKeep := false
	if c.legacy.Enabled() && d.Status == 200 && d.BusinessCode != nil && *d.BusinessCode == 0 {
		auth, err := url.Parse(c.states.AuthURL)
		if err == nil && c.legacy.Allows(auth.String()) && auth.EscapedPath() == "/auth.cgi" {
			pin := func(kind, raw string) string {
				if raw == "" || c.legacy.Allows(raw) {
					return raw
				}
				label := "invalid"
				u, parseErr := url.Parse(raw)
				if parseErr == nil && u.User == nil {
					switch {
					case u.Host == "" && u.Scheme == "":
						label = "relative"
					case u.Hostname() != auth.Hostname():
						label = "different_host"
					case u.Scheme != auth.Scheme:
						label = "different_scheme"
					case u.Port() != auth.Port():
						label = "different_port"
					}
				}
				if kind == "term" {
					c.termLocation = label + "_pinned"
				}
				// Keep relative operator path and query only when resolution stays on the pinned authority.
				if kind == "term" && label == "relative" && strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
					if u.Fragment == "" && u.EscapedPath() == "/term.cgi" {
						resolved := auth.ResolveReference(u)
						if c.legacy.Allows(resolved.String()) {
							c.termLocation = "relative_same_origin"
							return resolved.String()
						}
					}
				}
				return (&url.URL{Scheme: auth.Scheme, Host: auth.Host, Path: "/" + kind + ".cgi"}).String()
			}
			keep := pin("keep", reply.Keep)
			pinnedKeep = keep != reply.Keep
			reply.Keep, reply.Term = keep, pin("term", reply.Term)
		}
	}
	if reply.Keep != "" && !c.approvedEndpoint(reply.Keep) {
		return fail("keep_origin", errSessionEndpoint)
	}
	if reply.Term != "" && !c.approvedEndpoint(reply.Term) {
		return fail("term_origin", errSessionEndpoint)
	}
	if reply.Keep == "" && !c.legacy.Enabled() {
		return fail("missing_keep_url", errSessionEndpoint)
	}
	c.keepURL, c.termURL, c.keepRetry = reply.Keep, reply.Term, heartbeatInterval(reply.KeepRetry)
	if reply.Code == "" {
		if reply.HasCode {
			return fail("empty_response_code", nil)
		}
		return fail("missing_response_code", nil)
	}
	if pinnedKeep {
		return fail("pinned_keep_pending", nil)
	}
	if reply.Keep == "" {
		return fail("missing_keep_url", nil)
	}
	return nil
}

func heartbeatInterval(value string) time.Duration {
	n, e := strconv.Atoi(value)
	if e != nil || n < 1 || n > 3600 {
		return 0
	}
	return time.Duration(n) * time.Second
}

func (c *Client) heartbeat(ctx context.Context, ticket string) error {
	payload := c.sessionPayload(ticket)
	decrypted, err := c.exchange(ctx, c.keepURL, payload, "heartbeat")
	if err != nil {
		return err
	}
	reply, e := parseReply(decrypted)
	if e != nil || (reply.Code != "" && reply.Code != "0") {
		return fmt.Errorf("invalid heartbeat")
	}
	interval := reply.Interval
	if interval == "" {
		interval = reply.KeepRetry
	}
	if d := heartbeatInterval(interval); d != 0 {
		c.keepRetry = d
		return nil
	}
	if reply.Code == "0" && interval == "" {
		return nil
	}
	return fmt.Errorf("unconfirmed heartbeat")
}

// Acknowledgement concerns the owned session only. It is NOT evidence of Internet loss.
type logoutResult string

const (
	notSent      logoutResult = "注销未发送"
	unconfirmed  logoutResult = "注销未确认"
	acknowledged logoutResult = "注销请求已获确认"
)

func (c *Client) Term(ctx context.Context) (logoutResult, string) {
	if !c.states.logged || c.termURL == "" {
		return unconfirmed, "未发送：无有效会话或注销地址"
	}
	encrypted, err := c.session.Encrypt(c.sessionPayload(c.states.ticket))
	if err != nil {
		return unconfirmed, "加密未完成"
	}
	// Retire the protocol client's idle socket, not its pinned transport
	// or interface binding. Do not replay a POST with an unknown outcome.
	c.httpClient.CloseIdleConnections()
	var connected, written, firstByte atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
		WroteRequest: func(i httptrace.WroteRequestInfo) {
			if i.Err == nil {
				written.Store(true)
			}
		},
		GotFirstResponseByte: func() { firstByte.Store(true) },
	})
	trace := &network.AuthResponseError{}
	data, e := c.post(network.TraceResponse(ctx, trace), c.termURL, encrypted)
	if e != nil {
		var d *network.AuthResponseError
		if !errors.As(e, &d) {
			return unconfirmed, "请求未完成"
		}
		if !c.legacy.Enabled() || !d.EmptySuccess {
			detail := logoutTrace(d, d.Reason)
			if d.Status == 0 {
				// Observed milestones only. A local write is not proof of receipt.
				detail += fmt.Sprintf(" 已连接=%t 已写出=%t 收到首字节=%t", connected.Load(), written.Load(), firstByte.Load())
				if !connected.Load() && !written.Load() && !firstByte.Load() {
					return notSent, detail
				}
			}
			return unconfirmed, detail
		}
		trace = d
	} else {
		plain, e := c.session.Decrypt(strings.TrimSpace(data))
		if e != nil {
			return unconfirmed, logoutTrace(trace, "decrypt_failed")
		}
		reply, err := parseReply(plain)
		if err != nil || reply.Code == "" {
			return unconfirmed, logoutTrace(trace, "invalid_xml")
		}
		if reply.Code != "0" {
			return unconfirmed, logoutTrace(trace, "xml_rejected")
		}
	}
	c.resetSession()
	return acknowledged, logoutTrace(trace, "ack")
}

// These are local classifications, not raw network values or errors.
func logoutTrace(d *network.AuthResponseError, category string) string {
	switch category {
	case "timeout", "cancelled", "transport_failed", "connection_closed", "empty_body", "ambiguous_header", "http_status", "server_rejected", "body_read_failed", "decrypt_failed", "invalid_xml", "xml_rejected", "ack":
	default:
		category = "unconfirmed"
	}
	code := "-"
	if d.BusinessCode != nil && *d.BusinessCode >= 0 && *d.BusinessCode <= 99999 {
		code = strconv.Itoa(*d.BusinessCode)
	}
	return fmt.Sprintf("HTTP=%d Error-Code=%s %s", d.Status, code, category)
}

// d8237e4 falls back to the pinned auth URL for a ticket-only heartbeat.
// A successful internet probe alone never establishes session ownership.
func (c *Client) canVerifySession(err error) bool {
	var d *network.AuthResponseError
	if !c.legacy.Enabled() || c.confirmLegacy == nil || !errors.As(err, &d) || d.Status != 200 || (d.BusinessCode != nil && *d.BusinessCode != 0) {
		return false
	}
	switch d.Reason {
	case "pinned_keep_pending", "missing_response_code", "missing_keep_url", "empty_body", "decrypt_failed", "invalid_xml":
		return true
	}
	return false
}

func (c *Client) sessionPayload(ticket string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<request>
    <user-agent>`+network.UserAgent+`</user-agent>
    <client-id>%s</client-id>
    <local-time>%s</local-time>
    <host-name>%s</host-name>
    <ipv4>%s</ipv4>
    <ticket>%s</ticket>
    <ipv6></ipv6>
    <mac>%s</mac>
    <ostag>%s</ostag>
</request>`,
		c.states.clientID,
		utils.GetTime(),
		HostName,
		c.states.UserIP,
		xmlEscape(ticket),
		c.states.macAddress,
		HostName,
	)

}

func (c *Client) exchange(ctx context.Context, endpoint, payload, phase string) (string, error) {
	encrypted, err := c.session.Encrypt(payload)
	if err != nil {
		return "", fmt.Errorf("encrypt %s payload: %w", phase, err)
	}
	data, err := c.post(ctx, endpoint, encrypted)
	if err != nil {
		return "", err
	}
	decrypted, err := c.session.Decrypt(strings.TrimSpace(data))
	if err != nil {
		return "", fmt.Errorf("decrypt %s response: %w", phase, err)
	}
	return decrypted, nil
}
