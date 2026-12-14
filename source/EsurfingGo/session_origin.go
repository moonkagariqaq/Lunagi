package main

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

var errSessionTarget = errors.New("session target is not on the login origin")

type sessionOrigin struct {
	scheme, host, port string
}

func getSessionOrigin(raw string) (sessionOrigin, error) {
	if raw != strings.TrimSpace(raw) || strings.ContainsAny(raw, "\r\n\t\\#") {
		return sessionOrigin{}, errSessionTarget
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" ||
		(u.Scheme != "http" && u.Scheme != "https") || strings.HasSuffix(u.Host, ":") {
		return sessionOrigin{}, errSessionTarget
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	} else {
		value, err := strconv.ParseUint(port, 10, 16)
		if err != nil || value == 0 {
			return sessionOrigin{}, errSessionTarget
		}
		port = strconv.FormatUint(value, 10)
	}
	return sessionOrigin{u.Scheme, strings.ToLower(u.Hostname()), port}, nil
}

// A login reply cannot authorize a different destination for the resulting ticket.
// Same origin is a scope restriction, not proof that an HTTP peer is trustworthy.
func (c *Client) bindSessionTargets(login, keep, term string) error {
	origin, err := getSessionOrigin(login)
	if err != nil {
		return err
	}
	for _, raw := range []string{keep, term} {
		if raw == "" {
			continue
		}
		other, err := getSessionOrigin(raw)
		if err != nil || other != origin {
			return errSessionTarget
		}
	}
	c.loginURL, c.keepURL, c.termURL = login, keep, term
	return nil
}

func (c *Client) heartbeatTarget() (string, error) {
	if c.keepURL != "" {
		return c.keepURL, nil
	}
	if c.loginURL == "" {
		return "", errSessionTarget
	}
	return c.loginURL, nil
}
