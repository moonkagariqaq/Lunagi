package main

import (
	"context"
	"errors"

	"esurfing/network"
	"esurfing/utils"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	unmappedRetry = "未映射"
	repeatedRetry = "重复候选"
	ticketRetry   = "候选取票码1"
)

func ticketRetryPause(attempt int, reason string) time.Duration {
	if attempt == 1 && reason == unmappedRetry {
		return 0
	}
	return 2 * time.Second
}

// Only this phase may retry. A login is never replayed here.
func (c *Client) acquireTicket(ctx context.Context, portal string, stillBound func() bool, tm *authTiming) error {
	plain := strings.HasPrefix(strings.ToLower(portal), "http://")
	const maxAttempts = 4
	tried := map[string]bool{}
	var retry string
	for attempt := range maxAttempts {
		if attempt > 0 {
			c.httpClient.CloseIdleConnections()
			if tm.reasons != "" {
				tm.reasons += ","
			}
			tm.reasons += retry
			if d := ticketRetryPause(attempt, retry); d > 0 {
				wait := time.Now()
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(d):
					tm.retry += time.Since(wait)
				}
			}
		}
		if ctx.Err() != nil || !stillBound() {
			return failure("binding", "changed", nil)
		}
		tm.attempts++
		mark := time.Now()
		err := c.discover(ctx, &portal, plain, stillBound)
		tm.portal += time.Since(mark)
		if err != nil {
			return err
		}

		mark = time.Now()
		body, err := network.PostRawContext(ctx, c.httpClient, c.states.TicketURL, &c.states)
		if err != nil {
			tm.negotiation += time.Since(mark)
			return failure("negotiation", "failed", err)
		}
		frame := c.session.initialize(body, c.legacy.Enabled())
		tm.negotiation += time.Since(mark)
		repeat := frame.candidate && tried[frame.profile]
		if !c.session.IsInitialized() || repeat {
			if !c.legacy.Enabled() || (!repeat && frame.reason != "unmapped_profile") {
				break
			}
			retry = unmappedRetry
			if repeat {
				c.session.Free()
				retry = repeatedRetry
			}
			continue
		}
		c.states.algoID = c.session.GetAlgoID()
		if plain && !c.legacy.Enabled() {
			return failure("trust", "no_authenticated_channel", nil)
		}
		if c.states.UserIP == "" {
			return failure("ticket", "missing_user_ip", nil)
		}
		if !stillBound() {
			return failure("binding", "changed", nil)
		}
		tm.tickets++
		mark = time.Now()
		ticket, err := c.getTicket(ctx)
		tm.ticket += time.Since(mark)
		if err == nil {
			if !stillBound() {
				return failure("binding", "changed", nil)
			}
			c.states.ticket = ticket
			return nil
		}
		var resp *network.AuthResponseError
		if !frame.candidate || attempt+1 == maxAttempts || !errors.As(err, &resp) || resp.Status != 200 || resp.BusinessCode == nil || *resp.BusinessCode != 1 {
			return failure("ticket", "failed", err)
		}
		retry = ticketRetry
		tried[frame.profile] = true
		c.session.Free()
		c.states.algoID = network.InitialID
	}
	return failure("negotiation", "unsupported_response", nil)
}

func (c *Client) discover(ctx context.Context, entry *string, plain bool, stillBound func() bool) error {
	portal := *entry
	// An AC-only hint is a constraint, not a one-sided request parameter.
	var expectedAC, expectedUser string
	if c.legacy.Enabled() {
		u, err := url.Parse(portal)
		if err != nil || !network.ValidatePortal(portal) {
			return failure("portal", "invalid_or_unavailable", nil)
		}
		q := u.Query()
		expectedAC, expectedUser = q.Get("wlanacip"), q.Get("wlanuserip")
		if expectedAC != "" && expectedUser == "" {
			u.RawQuery = ""
			portal = u.String()
		}
	}
	c.states = newAttempt()
	read := func(entry, unavailable string) (network.ConfigResult, error) {
		cfg, err := network.DiscoverContext(ctx, c.httpClient, &c.states, entry)
		if err != nil {
			return cfg, failure("portal", unavailable, nil)
		}
		if (!plain || c.legacy.Enabled()) && (!c.approvedEndpoint(cfg.TicketURL) || !c.approvedEndpoint(cfg.AuthURL)) {
			return cfg, failure("portal", "endpoint_not_approved", nil)
		}
		return cfg, nil
	}
	cfg, e := read(portal, "invalid_or_unavailable")
	if e != nil {
		return e
	}
	if c.legacy.Enabled() {
		if (expectedAC != "" && cfg.AcIP != expectedAC) || (cfg.UserIP != "" && network.LocalCampusIPv4(cfg.UserIP, true) == "") {
			return failure("portal", "address_mismatch", nil)
		}
		// Never submit against an address pair contradicted by this config.
		if expectedUser != "" {
			user := c.legacy.PortalAddressFor(portal, cfg.AcIP)
			if user == "" || (cfg.UserIP != "" || c.requireAddressEcho) && cfg.UserIP != user {
				return failure("portal", "address_mismatch", nil)
			}
			cfg.UserIP = user
		}
	}
	if c.legacy.Enabled() && cfg.UserIP == "" && c.resolveLegacyAddress != nil && stillBound() {
		address, source := c.resolveLegacyAddress(ctx, cfg.AcIP)
		if !stillBound() {
			return failure("binding", "changed", nil)
		}
		if address != "" {
			enriched, err := c.legacy.PortalWithClientIPv4(portal, cfg.AcIP, address)
			if err != nil {
				return failure("portal", "address_mismatch", nil)
			}
			fresh, err := read(enriched, "enriched_portal_unavailable")
			if err != nil {
				return err
			}
			if fresh.AcIP != cfg.AcIP || (fresh.UserIP != "" && fresh.UserIP != address) {
				return failure("portal", "address_mismatch", nil)
			}
			// A NIC address may actually be private behind an unmarked router.
			// Unlike a current captive pair or a gateway read, do not assume
			// that it is the campus-side address on an AC-only response.
			if source == "address_from_bound_adapter" && fresh.UserIP == "" {
				return failure("portal", "missing_user_ip", nil)
			}
			portal, cfg = enriched, fresh
			cfg.UserIP = address
		}
	}
	if c.legacy.Enabled() && cfg.UserIP == "" && c.resolveLegacyAddress != nil {
		return failure("portal", "missing_user_ip", nil)
	}
	if c.legacy.Enabled() {
		auth, err := url.Parse(cfg.AuthURL)
		if err != nil || auth.EscapedPath() != "/auth.cgi" {
			return failure("portal", "endpoint_not_approved", nil)
		}
	}
	c.states.ConfigResult = cfg
	if !stillBound() {
		return failure("binding", "changed", nil)
	}

	*entry = portal
	return nil
}
func (c *Client) getTicket(ctx context.Context) (string, error) {
	payload := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<request>
    <user-agent>`+network.UserAgent+`</user-agent>
    <client-id>%s</client-id>
    <local-time>%s</local-time>
    <host-name>%s</host-name>
    <ipv4>%s</ipv4>
    <ipv6></ipv6>
    <mac>%s</mac>
    <ostag>%s</ostag>
    <gwip>%s</gwip>
</request>`,
		c.states.clientID,
		utils.GetTime(),
		HostName,
		c.states.UserIP,
		c.states.macAddress,
		HostName,
		c.states.AcIP,
	)

	decrypted, err := c.exchange(ctx, c.states.TicketURL, payload, "ticket")
	if err != nil {
		return "", err
	}
	reply, e := parseReply(decrypted)
	if e != nil || reply.Ticket == "" || (reply.Code != "" && reply.Code != "0") {
		return "", fmt.Errorf("ticket rejected")
	}
	return reply.Ticket, nil
}
