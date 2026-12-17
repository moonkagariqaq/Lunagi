package main

import (
	"cmp"
	"context"
	"errors"
	"esurfing/network"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

const (
	mainExit   = "https://" + network.PrimaryHost + "/generate_204"
	secondExit = "https://" + network.BackupHost + "/generate_204"
)

type adapter struct {
	Name, IP, Gateway string
	Index             int
}

func (a adapter) current() bool {
	return a.matches(bindingFor(a.Name))
}

// A gateway can change even when the same Ethernet interface keeps its IP.
// A missing gateway alone is not proof of a broken route.
func (a adapter) matches(now adapter, err error) bool {
	return err == nil && a.Index > 0 && a.Name != "" && now == a
}

// A temporarily absent binding is not evidence that the server expired
// the session. Never use a ticket until the entire original tuple matches.
func (a adapter) compare(now adapter, err error) error {
	if err != nil {
		return errLink
	}
	if a.matches(now, nil) {
		return nil
	}
	if now.Gateway == "" && a.Gateway != "" {
		now.Gateway = a.Gateway
		if a.matches(now, nil) {
			return errLink
		}
	}
	return errNewBinding
}

var errNewBinding = errors.New("binding/replaced")
var errBeforeLogin = errors.New("binding/before_login") // reserved for the check before c.login
var errLink = errors.New("binding/not_ready")
var errNoPortal = errors.New("recovery/portal_missing")

// Preserve the local binding at the failed anonymous discovery, not an admission result.
type discoveryDNSError struct{ nic adapter }

func (*discoveryDNSError) Error() string { return errNoPortal.Error() }
func (*discoveryDNSError) Unwrap() error { return errNoPortal }

var errDenied = errors.New("login/rejected")

type route struct {
	Network, Portal string
	Router          bool `json:"AutoPortalIP"`
}

// Derive the approved origin and the clean entry from the very same validated
// URL; old saved address pairs must never carry across a reconnect.
func (r route) endpoint() (*url.URL, network.LegacyHTTP) {
	if len(r.Portal) > 2048 || len(r.Network) > 512 || strings.ContainsAny(r.Network, "\r\n\x00") || !network.ValidatePortal(r.Portal) {
		return nil, network.LegacyHTTP{}
	}
	u, _ := url.Parse(r.Portal)
	fence, err := network.ParseLegacyHTTP(u.Scheme + "://" + u.Host)
	if err != nil || !fence.Allows(r.Portal) {
		return nil, network.LegacyHTTP{}
	}
	u.RawQuery, u.ForceQuery = "", false
	return u, fence
}
func (r route) valid() bool { u, _ := r.endpoint(); return u != nil }

// Only the owner authorizes Submit. Probes use independent transports and never touch the protocol client.
type link interface {
	Device() adapter
	binding() error
	Submit(context.Context, Options, *authTiming) (time.Duration, bool, error)
	Keep(context.Context, bool) (time.Duration, error)
	Probe(context.Context, bool, bool) observation
	End(context.Context) logoutReport
	Close()
}
type observation struct {
	online   bool
	binding  error
	portal   portalSample
	elapsed  time.Duration
	finished time.Time
}

// Scoped to a single monitor result. Never retained on the engine, client
// or disk. Only a complete current pair can retire an established session.
type portalSample struct {
	hint network.PortalEvidence
	nic  adapter
	at   time.Time
}

func (p portalSample) usable(nic adapter) bool {
	return p.hint.Complete() && p.nic.matches(nic, nil) && time.Since(p.at) <= observationMaxAge
}

type campus struct {
	entry     *url.URL
	nic       adapter
	base      *http.Transport
	exit      *http.Client
	protocol  *Client
	router    bool
	selection string
	wan       string
	recheck   time.Time
}

func (l *campus) Device() adapter { return l.nic }
func (l *campus) Close() {
	l.protocol.resetSession()
	l.closeIdle()
}
func (l *campus) closeIdle() {
	for _, c := range []*http.Client{l.protocol.httpClient, l.exit} {
		if c != nil {
			c.CloseIdleConnections()
		}
	}
	l.base.CloseIdleConnections()
}
func (l *campus) binding() error {
	now, err := bindingFor(l.nic.Name)
	if err != nil && l.selection == "" {
		// Auto selection may already have a usable replacement adapter.
		now, err = pickAdapter("")
	}
	return l.nic.compare(now, err)
}

func (l *campus) checks(valid func() bool) (exitCheck, exitCheck) {
	return func(c context.Context) bool { return checkOnline(c, l.exit, mainExit, valid) }, func(c context.Context) bool { return checkOnline(c, l.exit, secondExit, valid) }
}

// Called only when the portal has supplied its controller but no user address.
// The caller requests a fresh config with both addresses and checks for conflicts.
func (l *campus) missingAddress(ctx context.Context, tm *authTiming, read func(context.Context, adapter, http.RoundTripper) string) (string, string) {
	if !l.router {
		tm.source = "网卡待核对"
		return network.LocalCampusIPv4(l.nic.IP, true), "address_from_bound_adapter"
	}
	tm.source = "路由器查询"
	mark := time.Now()
	l.wan = read(ctx, l.nic, l.base)
	if d := observer.Load(); d != nil {
		d.change(fmt.Sprintf("wan_address_observed if=%d", l.nic.Index), d.address(l.wan))
	}
	tm.router += time.Since(mark)
	l.recheck = time.Now().Add(time.Minute)
	return l.wan, "address_from_router"
}

// Owned by the service's serialized opener. Only dial destinations survive,
// never the redirect, WAN address, ticket or an authorization decision.
var httpPeers = [...]string{network.PrimaryHost + ":80", network.BackupHost + ":80"}

type recentPeers struct {
	nic   adapter
	at    time.Time
	peers [2]string
}

// Only the two public HTTP checks use this dialer. The protocol and TLS
// transports have already been cloned. Keep the original URL and Host.
// A stale destination gets one attempt, then normal DNS on the next round.
func (p *recentPeers) bind(base *http.Transport, nic adapter) func(bool) bool {
	old := *p
	*p = recentPeers{}
	use := old.nic.matches(nic, nil) && time.Since(old.at) < 15*time.Minute
	dial := base.DialContext
	var seen [2]atomic.Pointer[net.TCPAddr]
	var used atomic.Bool
	base.DialContext = func(ctx context.Context, proto, addr string) (net.Conn, error) {
		i := slices.Index(httpPeers[:], addr)
		if i < 0 {
			return dial(ctx, proto, addr)
		}
		if use {
			used.Store(true)
			return dial(ctx, proto, old.peers[i])
		}
		conn, err := dial(ctx, proto, addr)
		if err == nil {
			if a, ok := conn.RemoteAddr().(*net.TCPAddr); ok && a.Port == 80 && a.IP.To4() != nil && a.IP.IsGlobalUnicast() && !a.IP.IsPrivate() {
				seen[i].Store(a)
			}
		}
		return conn, err
	}
	return func(accepted bool) bool {
		if accepted && used.Load() {
			*p = old // Never extend the original expiry on reuse.
		} else if accepted {
			a, b := seen[0].Load(), seen[1].Load()
			if a != nil && b != nil && !a.IP.Equal(b.IP) {
				*p = recentPeers{nic, time.Now(), [2]string{a.String(), b.String()}}
			}
		}
		return used.Load()
	}
}

func (recent *recentPeers) openCampus(ctx context.Context, r route, require bool, previous portalSample, tm *authTiming) (opened link, online bool, err error) {
	nic, e := pickAdapter(r.Network)
	if e != nil {
		return nil, false, errLink
	}
	entry, origin := r.endpoint()
	if entry == nil {
		return nil, false, errDenied
	}
	base, e := boundTransport(nic.IP, nic.Index)
	if e != nil {
		return nil, false, errLink
	}
	c := &Client{legacy: origin}
	l := &campus{nic: nic, base: base, protocol: c, selection: r.Network, entry: entry, router: r.Router}
	defer func() {
		if opened == nil {
			l.Close()
		}
	}()
	valid := func() bool { return ctx.Err() == nil && nic.current() }
	c.httpClient, e = c.legacy.Client(base)
	if e != nil {
		return nil, false, errDenied
	}
	// Both anonymous HTTPS targets use one connection pool; net/http
	// still keys TLS connections by host, and redirects are never followed.
	l.exit, e = trustedClientFor(base, trustedOrigin(network.PrimaryHost+":443"), trustedOrigin(network.BackupHost+":443"))
	if e != nil {
		return nil, false, errDenied
	}
	var finish func(bool) bool
	online, err = l.admit(ctx, func() network.PortalEvidence {
		discovery := base.Clone()
		defer discovery.CloseIdleConnections()
		finish = recent.bind(discovery, nic)
		return network.PortalQuery(ctx, discovery, entry)
	}, valid, require, previous, tm)
	if finish != nil && finish(err == nil && !online) {
		tm.discovery = "复用探测IP/" + tm.discovery
	}
	if err != nil {
		return nil, false, err
	}
	return l, online, nil
}

// HTTP decides only whether discovery should proceed. The configured
// endpoint, current adapter, fresh portal response and ticket are still mandatory.
func (l *campus) admit(ctx context.Context, discover func() network.PortalEvidence, valid func() bool, require bool, previous portalSample, tm *authTiming) (bool, error) {
	start := time.Now()
	entry := *l.entry // query must not outlive this attempt
	hint := previous.hint
	if previous.usable(l.nic) {
		hint.Detail = "恢复复用/" + hint.Detail
	} else {
		hint = discover()
	}
	tm.discovery = hint.Detail
	tm.address = time.Since(start)
	if ctx.Err() != nil || !valid() {
		return false, errLink
	}
	if hint.Public {
		tm.source = "公网204"
		return true, nil
	}
	complete := hint.Complete()
	if hint.Query == "" || (require && !complete) {
		tm.source = "无可用地址对"
		if hint.DNSUnavailable {
			return false, &discoveryDNSError{nic: l.nic}
		}
		return false, errNoPortal
	}
	tm.source = "当轮地址对"
	if !complete {
		tm.source = "仅控制器"
	}
	entry.RawQuery = hint.Query
	c := l.protocol
	c.requireAddressEcho = hint.RequireEcho
	c.resolveLegacyAddress = func(parent context.Context, ac string) (string, string) {
		return l.missingAddress(parent, tm, routerIPv4)
	}
	err := c.acquireTicket(ctx, entry.String(), valid, tm)
	if d := observer.Load(); d != nil && err == nil {
		d.change(fmt.Sprintf("ticket_client_address if=%d", l.nic.Index), fmt.Sprintf("router=%t alias=%s", l.router, d.address(c.states.UserIP)))
	}
	return false, err
}
func (l *campus) Submit(ctx context.Context, o Options, tm *authTiming) (time.Duration, bool, error) {
	c := l.protocol
	valid := func() bool { return ctx.Err() == nil && l.nic.current() }
	if !valid() {
		return 0, false, errBeforeLogin
	}
	c.confirmLegacy = func() bool {
		return waitOnline(ctx, func() bool { return l.firstExit(ctx, valid) }, valid)
	}
	defer func() { c.confirmLegacy = nil }()
	mark := time.Now()
	e := c.login(ctx, o)
	tm.login = time.Since(mark)
	o = Options{}
	var d *network.AuthResponseError
	if errors.Is(e, errLoginRejected) || errors.Is(e, errSessionEndpoint) || (errors.As(e, &d) && (d.Reason == "server_rejected" || (d.BusinessCode != nil && *d.BusinessCode != 0))) {
		return 0, false, errDenied
	}
	mark = time.Now()
	e = c.finishLogin(ctx, valid, e)
	tm.confirm = time.Since(mark)
	if e != nil {
		return 0, false, e
	}
	return cmp.Or(c.keepRetry, 3*time.Minute), c.inferred, nil
}
func (l *campus) Keep(ctx context.Context, resume bool) (time.Duration, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err := l.binding(); err != nil {
		return 0, err
	}
	if resume {
		l.closeIdle()
		// A restored local address can precede a working route. Bound only
		// this first attempt; a lost reply never proves session expiry.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
	}
	c := l.protocol
	e := c.heartbeat(ctx, c.states.ticket)
	if resume && ctx.Err() == context.DeadlineExceeded {
		var d *network.AuthResponseError
		if errors.As(e, &d) && d.Reason == "body_read_failed" && (d.BusinessCode == nil || *d.BusinessCode == 0) {
			e = &network.AuthResponseError{Reason: "timeout", Cause: e}
		}
	}
	if e == nil || transientHeartbeat(e) {
		if err := l.binding(); err != nil {
			return 0, err
		}
	}
	return cmp.Or(c.keepRetry, 3*time.Minute), e
}
func monitorExit(ctx context.Context, retry bool, a, b exitCheck, base http.RoundTripper, entry *url.URL) observation {
	var sample portalSample
	online, captive := probeExit(ctx, retry, a, b, func(c context.Context) bool {
		hint := network.PortalQuery(c, base, entry)
		sample = portalSample{hint: hint, at: time.Now()}
		return hint.Complete()
	})
	// Only read sample after receiving the portal callback's result. An
	// earlier verified HTTPS success may have canceled it mid-request.
	if captive {
		return observation{portal: sample}
	}
	return observation{online: online}
}

func (l *campus) firstExit(ctx context.Context, valid func() bool) bool {
	a, b := l.checks(valid)
	ok, _ := probeWithDelay(ctx, false, a, b, nil, 150*time.Millisecond)
	return ok
}
func (l *campus) Probe(ctx context.Context, first, retry bool) observation {
	if err := l.binding(); err != nil {
		return observation{binding: err}
	}
	anonymous := func() bool { return ctx.Err() == nil }
	var o observation
	if first {
		o.online = l.firstExit(ctx, anonymous)
	} else {
		// Read the selected binding once before and once after the entire
		// *anonymous* observation. Transports stay bound to the selected IP/NIC.
		// The actor discards changed/missing bindings before consuming any 204.
		// Login confirmation takes firstExit instead, with its own binding guard.
		a, b := l.checks(anonymous)
		o = monitorExit(ctx, retry, a, b, l.base, l.entry)
		o.portal.nic = l.nic
	}
	if l.wan != "" && time.Now().After(l.recheck) && ctx.Err() == nil {
		l.recheck = time.Now().Add(time.Minute)
		if got := routerIPv4(ctx, l.nic, l.base); got != "" && got != l.wan {
			select {
			case <-ctx.Done():
				return observation{}
			case <-time.After(time.Second):
			}
			if routerIPv4(ctx, l.nic, l.base) == got {
				if d := observer.Load(); d != nil {
					d.change(fmt.Sprintf("wan_address_observed if=%d", l.nic.Index), d.address(got))
				}
				return observation{binding: errNewBinding}
			}
		}
	}
	if err := l.binding(); err != nil {
		return observation{binding: err}
	}
	return o
}

type logoutReport struct {
	ack    logoutResult
	detail string
}

// A reply concerns this session only. Public reachability proves neither
// logout nor failure, and must not delay releasing the old connection.
func (l *campus) End(ctx context.Context) logoutReport {
	now, bindErr := bindingFor(l.nic.Name)
	if !l.nic.matches(now, bindErr) {
		diagnosticEvent(fmt.Sprintf("logout_not_sent binding_available=%t same_index=%t same_name=%t same_ip=%t same_gateway=%t", bindErr == nil, now.Index == l.nic.Index, now.Name == l.nic.Name, now.IP == l.nic.IP, now.Gateway == l.nic.Gateway))
		return logoutReport{ack: unconfirmed, detail: "注销未发送：网卡已变化"}
	}
	c := l.protocol
	mode := c.termLocation
	if mode == "" && c.termURL != "" {
		mode = "same_origin"
	}
	start := time.Now()
	ack, reason := c.Term(ctx)
	return logoutReport{ack: ack, detail: fmt.Sprintf("注销应答 路径=%s %s 耗时(ms)=%d", mode, reason, time.Since(start).Milliseconds())}
}
