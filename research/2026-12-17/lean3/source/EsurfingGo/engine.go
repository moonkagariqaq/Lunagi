package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"math/rand/v2"
	"strings"
	"time"
)

const release = "minimal-4"

// One bounded POST. A timeout is never a server acknowledgement.
const logoutBudget = 500 * time.Millisecond

type settings struct {
	route
	LegacySmart                              bool `json:"Smart,omitempty"`
	OwnerSid, AccountVersion, User, Password string
	Remember, Automatic                      bool
}

// Accept old GUIs and disk profiles. AutoPortalIP remains the serialized
// routing bit for rollback. Old Smart=true always selected direct mode.
func (s *settings) normalizeRoute() {
	if s.LegacySmart {
		s.Router = false
		s.LegacySmart = false
	}
}
func (s settings) complete() bool {
	return strings.TrimSpace(s.User) != "" && s.Password != "" && len(s.User)+len(s.Password) <= 8192
}
func (s settings) secret() Options { return Options{LoginUser: s.User, LoginPassword: s.Password} }
func (s settings) safe() settings  { s.User, s.Password = "", ""; return s }

// These three pieces of intent must outlive a crash. No ticket or session key goes to disk.
type profile struct {
	settings
	ManualStop, Rejected bool
	PendingUntil         int64
}
type repository interface {
	read() (profile, error)
	write(profile) error
	log(string)
	remember(route)
	totals() (int, int)
}
type snapshot struct {
	Running, Desired, Installed                                       bool
	Since, Heartbeat                                                  int64
	Drops, Recoveries                                                 int
	Version, State, Message, Network, LogToken, AccountVersion, Error string
	Logs                                                              []string
}
type request struct {
	Trace         int32
	received      time.Time
	Action, Token string
	Settings      *settings
}
type call struct {
	req   request
	reply chan snapshot
}
type opener func(context.Context, route, bool, portalSample, *authTiming) (link, bool, error)
type operation uint8

const (
	none operation = iota
	opening
	submitting
	keeping
	ending
	probing
)

// One owner for the entire lifetime of the service. At most one protocol
// operation and one independent egress check can be in flight. No channel
// takes ownership of credentials except the one, authorized Submit call.
type cycle struct {
	handoff                             portalSample
	checking                            bool
	active                              link
	owned, paused, retiring, wantLogout bool
	activeRoute                         route
	profileChanged                      bool
	ctx                                 context.Context
	cancel                              context.CancelFunc
	op                                  operation

	beat, probe, lastRedirect, started time.Time
	bad, beatFailures                  int
	timing                             authTiming
}
type engine struct {
	settled chan func()
	cycle
	diagCommand              request
	repo                     repository
	open                     opener
	commands                 chan call
	interfaceWake            chan uint32
	current                  profile // no account or password
	temporary                Options
	snap                     snapshot
	wake, lost time.Time
	dnsBinding               adapter
	failures                 int
	stopping                 bool
}

func newEngine(repo repository, open opener, boot bool) (*engine, error) {
	p, err := repo.read()
	if err != nil {
		return nil, err
	}
	if p.Remember && !p.complete() {
		return nil, errors.New("incomplete profile")
	}
	if boot && p.ManualStop {
		p.ManualStop = false
		if err = repo.write(p); err != nil {
			return nil, err
		}
	}
	p.settings = p.safe()
	e := &engine{repo: repo, open: open, commands: make(chan call), interfaceWake: make(chan uint32, 1), settled: make(chan func(), 2), current: p}
	e.snap = snapshot{Version: release, Installed: true, State: "idle", Message: "尚未连接", AccountVersion: p.AccountVersion, LogToken: uuid.NewString(), Logs: []string{}}
	if p.Rejected {
		e.set("rejected", "登录未通过，已暂停自动提交")
	} else if p.Automatic && p.Remember && !p.ManualStop {
		e.snap.Desired = true
		e.schedule(0)
	}
	return e, nil
}
func ticks(t time.Time) int64 { return t.UnixNano()/100 + 621355968000000000 }
func (e *engine) note(s string) {
	if s == "" {
		return
	}
	e.repo.log(s)
	e.snap.Logs = append(e.snap.Logs, time.Now().Format("15:04:05.000")+"  "+s)
	if len(e.snap.Logs) > 120 {
		e.snap.Logs = e.snap.Logs[len(e.snap.Logs)-120:]
	}
	e.snap.LogToken = uuid.NewString()
}
func (e *engine) set(state, msg string) {
	if e.snap.State == state && e.snap.Message == msg {
		return
	}
	e.snap.State, e.snap.Message = state, msg
	e.note(msg)
	req := e.diagCommand
	if req.Trace > 0 && ((req.Action == "connect" && (state == "online" || state == "external" || state == "rejected")) || (req.Action == "disconnect" && (state == "idle" || state == "unsent") && msg != "正在停止连接")) {
		at := time.Now()
		traceEvent(req, "network_outcome_"+state, at, at.Sub(req.received).Milliseconds())
		e.diagCommand = request{}
	}
}
func (e *engine) read(token string) snapshot {
	s := e.snap
	s.Running = e.active != nil || e.op != none
	s.Drops, s.Recoveries = e.repo.totals()
	if token == s.LogToken {
		s.Logs = nil
	} else {
		s.Logs = append([]string{}, s.Logs...)
	}
	return s
}

// A copy read just before use, serialized with all account changes. A stale
// UI or a failed durable write cannot authorize a submission.
func (e *engine) load() (profile, error) {
	p, err := e.repo.read()
	if err != nil || p.safe() != e.current.settings {
		return profile{}, errors.New("stale settings")
	}
	return p, nil
}
func (e *engine) persist(p profile) error {
	if !p.Remember {
		p.settings = p.safe()
		p.Automatic = false
	}
	if err := e.repo.write(p); err != nil {
		return err
	}
	p.settings = p.safe()
	e.current = p
	e.snap.AccountVersion = p.AccountVersion
	return nil
}
func (e *engine) schedule(delay time.Duration) {
	e.wake = time.Now().Add(delay)
	if at := time.Unix(e.current.PendingUntil, 0); at.After(e.wake) {
		e.wake = at
		e.set("waiting", fmt.Sprintf("登录结果未知，需复核门户 · %d 秒后重试", int(time.Until(at).Seconds())+1))
	}
}

// Only advance the first short retry on a confirmed session after a
// link loss. Repeated notifications cannot defeat the long backoff.
func (e *engine) firstRecoveryRetry() bool {
	return e.owned && e.snap.Since != 0 && !e.lost.IsZero() && e.beatFailures == 1 && e.op == none
}

// Existing notifications are local hints. Compare the selected tuple instead of
// restarting discovery for every virtual NIC / duplicate address notification.
func (e *engine) dnsNetworkChange(index uint32, lookup func(string) (adapter, error)) {
	if e.dnsBinding.Index == 0 || e.op != none || !e.running() || e.active != nil || e.owned || e.current.ManualStop || e.current.Rejected || e.current.PendingUntil != 0 {
		return
	}
	now, err := lookup(e.current.Network)
	old := &e.dnsBinding
	if index != 0 && index != uint32(old.Index) && index != uint32(now.Index) {
		return
	}
	if err != nil || now.IP == "" || now.Gateway == "" {
		old.IP = "" // only remember the missing transition; never authorize a request
		return
	}
	if !old.matches(now, nil) {
		e.dnsBinding, e.failures = now, 0
		e.schedule(0)
		diagnosticEvent("rediscovery_hint selected_binding_ready next_discovery=now")
	}
}

// Treat IPv4 changes as local hints only; never probe a healthy link.
func (e *engine) networkChanged(index uint32, address bool) {
	if e.dnsBinding.Index != 0 {
		e.dnsNetworkChange(index, pickAdapter)
		return
	}
	// Zero is a system resume. Even before session confirmation an
	// address notification still has to belong to the selected adapter.
	if index != 0 && e.active != nil && uint32(e.active.Device().Index) != index {
		return
	}
	if index == 0 || !e.owned || e.snap.Since == 0 {
		if address {
			e.check()
		}
		return
	}
	if !e.running() {
		return
	}
	if e.paused || e.firstRecoveryRetry() {
		e.beat = time.Now()
		diagnosticEvent("resume_hint native_interface next_heartbeat=now")
	} else {
		e.bindingLost(e.active.binding())
	}
}

// Link-specific event classification shared by native changes, heartbeat and
// observations. A changed tuple is not the same as a temporarily missing NIC.
func (e *engine) bindingLost(err error) bool {
	switch err {
	case errNewBinding:
		e.fail("网卡或地址已变化", 0)
	case errLink:
		e.pauseLink()
	default:
		return false
	}
	return true
}

func (e *engine) running() bool { return e.snap.Desired && !e.stopping && !e.retiring }
func (e *engine) check() {
	if !e.running() {
		return
	}
	switch {
	case e.paused || e.firstRecoveryRetry():
		e.beat = time.Now()
	case e.active != nil && !e.checking && e.op != submitting:
		e.probe = time.Now()
	case e.active == nil && e.op == none:
		e.schedule(0)
	}
}

// An authorized user stop is effective even if the durable store is unavailable.
func (e *engine) halt(state, msg string, logout bool) {
	e.snap.Desired, e.temporary = false, Options{}
	e.set(state, msg)
	e.retire(logout)
}
func (e *engine) command(req request) string {
	s := req.Settings
	switch req.Action {
	case "status":
		return ""
	case "check":
		e.check()
		return ""
	case "save":
		if s == nil || !s.route.valid() || s.Remember && !s.complete() || len(s.User)+len(s.Password) > 8192 {
			return "设置无效或已变更，请重新打开界面"
		}
	case "connect", "disconnect":
		connect := req.Action == "connect"
		// An already-durable stop needs neither another protected disk write nor
		// a new UI trace. If the previous write failed, ManualStop stays false.
		if e.snap.Desired == connect && (connect || e.current.ManualStop && e.snap.State != "unsent") {
			if connect && e.snap.State == "external" {
				e.check() // recheck immediately without claiming an external session
			}
			return ""
		}
		e.diagCommand = request{Action: req.Action, Trace: req.Trace, received: req.received}
		if req.Action == "disconnect" {
			e.dnsBinding, e.lost = adapter{}, time.Time{}
			diagnosticEvent(fmt.Sprintf("manual_disconnect owned_session=%t operation=%d", e.owned, e.op))
			e.halt("idle", "正在停止连接", true)
		}
	default:
		return "未知命令"
	}
	p, err := e.load()
	if err != nil {
		return "无法读取或保存当前设置"
	}
	if req.Action != "disconnect" && s != nil && p.AccountVersion != s.AccountVersion {
		return "设置已变更，请重新打开界面"
	}
	switch req.Action {
	case "disconnect":
		p.ManualStop = true
		if e.persist(p) != nil {
			return "停止状态保存失败"
		}
	case "connect":
		if !p.route.valid() {
			return "请检查门户地址"
		}
		if !p.Remember && (s == nil || !s.complete()) {
			return "请先输入账号密码"
		}
		p.ManualStop, p.Rejected = false, false
		if e.persist(p) != nil {
			return "无法保存连接状态"
		}
		if !p.Remember {
			e.temporary = s.secret()
		}
		e.snap.Desired, e.failures = true, 0
		if e.retiring {
			e.set("finishing", "正在结束上次连接，随后重连")
		} else {
			e.set("checking", "正在检查网络")
		}
		e.schedule(0)
	case "save":
		s.normalizeRoute()
		updated := *s
		updated.OwnerSid = p.OwnerSid
		// A no-op save must not invalidate a live lease. Transient profiles
		// cannot be compared this way: their actual secrets are never on disk.
		if p.Remember && updated == p.settings {
			return ""
		}
		identityChanged := p.secret() != s.secret() || p.route != s.route || p.Remember != s.Remember
		restart := e.snap.Desired && (!e.owned || !e.lost.IsZero()) && identityChanged
		// Forgotten secrets cannot prove identity equality for a resumed lease.
		invalidate := identityChanged || !p.Remember
		p.settings = updated
		p.AccountVersion = uuid.NewString()
		if e.persist(p) != nil {
			return "无法保存设置"
		}
		e.profileChanged = e.profileChanged || invalidate
		e.temporary = Options{}
		if !s.Remember && e.snap.Desired && s.complete() {
			e.temporary = s.secret()
		}
		switch {
		case invalidate && e.snap.State == "unsent":
			e.halt("idle", "设置已变更，已停止", false)
		case restart && !s.complete():
			e.halt("idle", "已忘记账号", false)
		case restart:
			e.retire(false)
			e.schedule(0)
		}
	}
	return ""
}
func (e *engine) retire(logout bool) {
	if e.op == ending {
		return
	}
	e.retiring, e.wantLogout = true, e.wantLogout || logout
	if e.cancel != nil {
		e.cancel()
	}
	e.beat, e.probe = time.Time{}, time.Time{}
}

// One completion queue for the protocol worker and the independent probe.
// Only the event loop changes state, even when both finish together.
func (e *engine) launch(op operation, timeout time.Duration, work func(context.Context) func()) {
	parent := e.ctx
	if op == ending {
		parent = context.Background()
	}
	if op == probing {
		e.checking = true
	} else {
		e.op = op
	}
	go func() {
		ctx, cancel := context.WithTimeout(parent, timeout)
		defer cancel()
		apply := work(ctx)
		e.settled <- func() {
			if op == probing {
				e.checking = false
			} else {
				e.op = none
			}
			apply()
		}
	}()
}
func (e *engine) cleanup() {
	if !e.retiring || e.op != none {
		return
	}
	if e.wantLogout && e.owned && e.active != nil {
		e.wantLogout = false
		l := e.active
		// Retire the old transport before opening another. The POST always
		// completes locally; its response is never applied to a new link.
		e.launch(ending, logoutBudget, func(ctx context.Context) func() {
			report := l.End(ctx)
			return func() {
				e.note(report.detail)
				// Only a failed dial can leave an unambiguous session to retry.
				if report.ack == notSent && !e.stopping && !e.profileChanged && e.current.Remember {
					e.retiring, e.paused = false, true
					e.lost = time.Now()
					e.beat = e.lost
					if e.snap.Desired {
						e.set("checking", "正在确认原会话")
					} else {
						e.set("unsent", "注销未发送，自动连接已停止")
					}
					return
				}
				if e.snap.Desired {
					e.note(string(report.ack))
				} else {
					e.set("idle", string(report.ack))
				}
			}
		})
		return
	}
	// An anonymous observation does not own the session or its termination.
	// Join it before closing transports/replacing the cycle, not before End.
	if e.checking {
		return
	}
	// Clear the whole cycle after both workers join so that no session state can leak into the next one.
	if e.active != nil {
		e.active.Close()
	}
	if e.wantLogout && !e.snap.Desired {
		e.set("idle", "已停止 · 无本机已确认会话")
	}
	e.cycle = cycle{}
	e.snap.Since, e.snap.Heartbeat, e.snap.Network = 0, 0, ""
}
func (e *engine) markLost() {
	if e.snap.Since != 0 && e.lost.IsZero() {
		e.lost = time.Now()
		e.note("连接中断")
	}
}
// Use the same bounded recovery policy at boot, service restart and after a
// lost connection. A transient DNS failure gets at most 60 short retries.
const quickDNSAttempts = 60

func retryDelay(failures int, dns bool) time.Duration {
	backoff := [...]int{2, 5, 12, 30, 60, 300}
	secs := backoff[min(failures, len(backoff)-1)]
	if dns && failures < quickDNSAttempts {
		secs = min(secs, 5)
	}
	if secs >= 30 {
		secs += rand.IntN(secs/5 + 1)
	}
	return time.Duration(secs) * time.Second
}

func (e *engine) fail(msg string, delay time.Duration) {
	e.markLost()
	e.retire(false)
	if delay < 0 {
		delay = retryDelay(e.failures, e.dnsBinding.Index != 0)
		e.failures = min(e.failures+1, quickDNSAttempts)
	}
	diagnosticEvent(fmt.Sprintf("rediscovery_scheduled delay_ms=%d owned=%t", delay.Milliseconds(), e.owned))
	if delay > 0 {
		msg += fmt.Sprintf(" · %d 秒后重试", int(delay.Seconds()))
	}
	e.set("waiting", msg)
	e.schedule(delay)
}
func (e *engine) start(previous portalSample) {
	if !e.current.Remember && e.temporary.LoginPassword == "" {
		e.snap.Desired = false
		e.set("idle", "请先保存账号和密码")
		return
	}
	r, require := e.current.route, e.current.PendingUntil != 0
	e.activeRoute = r
	e.profileChanged = false
	e.started = time.Now()
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.timing = authTiming{}
	// A retry is still waiting for usable binding / a ticket, not submitting.
	if e.snap.State != "waiting" {
		e.set("checking", "正在检查网络")
	}
	e.launch(opening, 150*time.Second, func(ctx context.Context) func() {
		l, online, err := e.open(ctx, r, require, previous, &e.timing)
		return func() { e.opened(l, online, err) }
	})
}
func (e *engine) submit() {
	p, err := e.load()
	if err != nil || p.Rejected || p.PendingUntil > time.Now().Unix() {
		e.fail("配置已变化，未提交", 10*time.Second)
		return
	}
	secret := e.temporary
	if p.Remember {
		secret = p.secret()
	}
	if secret.LoginPassword == "" || secret.LoginUser == "" {
		e.halt("idle", "没有可用账号", false)
		return
	}
	priorPending := p.PendingUntil
	p.PendingUntil = time.Now().Add(time.Minute).Unix()
	if e.persist(p) != nil {
		e.fail("无法保存登录保护状态，未提交", 10*time.Second)
		return
	}
	e.set("connecting", "取票成功，正在登录")
	l := e.active
	e.launch(submitting, 50*time.Second, func(ctx context.Context) func() {
		period, inferred, err := l.Submit(ctx, secret, &e.timing)
		secret = Options{}
		return func() { e.submitted(period, inferred, err, priorPending) }
	})
}
func (e *engine) online() {
	if !e.lost.IsZero() {
		e.note(fmt.Sprintf("自动恢复 · %d 秒", int(time.Since(e.lost).Seconds())))
		e.lost = time.Time{}
	}
	if e.snap.Since == 0 {
		e.snap.Since = ticks(time.Now())
		e.note(e.timing.summary("已出网", e.started))
		e.repo.remember(e.activeRoute)
	}
	e.failures = 0
	e.set("online", "已连接校园网")
}

// Only the current confirmed owner can survive a missing adapter. Keep the
// same in-memory session, cancel old I/O and re-use the binding retry cadence.
// A wake can advance it immediately; no network I/O occurs without a match.
func (e *engine) pauseLink() {
	if !e.owned || e.snap.Since == 0 || e.profileChanged {
		e.fail("网卡或地址暂不可用", 0)
		return
	}
	e.markLost()
	e.cancel()
	// A readiness event arriving during a failed local lookup already
	// armed the next attempt. Do not overwrite it with the fallback timer.
	if !e.paused || e.beat.IsZero() {
		e.beat = time.Now().Add(2 * time.Second)
	}
	e.paused = true
	e.probe, e.lastRedirect = time.Time{}, time.Time{}
	e.bad, e.beatFailures = 0, 0
	e.set("waiting", "等待网络恢复 · 原会话暂停")
}

// The worker returns a typed continuation, executed by the one owner. Results
// cannot be dispatched as the wrong operation. No credential travels back.
func (e *engine) external() {
	e.set("external", "网络已通 · 本机未认证")
	e.probe = time.Now().Add(10 * time.Second)
}
func (e *engine) opened(l link, external bool, err error) {
	previous := e.dnsBinding
	e.active, e.dnsBinding = l, adapter{}
	if e.retiring {
		return
	}
	switch {
	case errors.Is(err, errLink):
		if previous.Index != 0 && e.current.PendingUntil == 0 {
			previous.IP = ""
			e.dnsBinding, e.failures = previous, 0
		}
		e.fail("等待网络恢复 · 网卡或地址暂不可用", 2*time.Second)
	case err != nil || l == nil:
		reason := "门户、协商或取票未完成"
		if err != nil {
			e.note(e.timing.summary("登录前未完成 "+admissionReason(err), e.started))
		}
		var dns *discoveryDNSError
		switch {
		case !errors.Is(err, errNoPortal):
		case e.current.PendingUntil != 0:
			reason = "登录结果未知，等待校园门户"
		default:
			reason = "无法确认是否需要登录，暂不提交"
			if errors.As(err, &dns) {
				if previous.Index != 0 && previous != dns.nic {
					e.failures = 0
				}
				e.dnsBinding = dns.nic
			}
		}
		e.fail(reason, -1)
	default:
		e.snap.Network = l.Device().Name
		if !external {
			e.submit()
			return
		}
		publicObserved(l.Device().Index, e.started, time.Now())
		e.note(e.timing.summary("已有公网，未提交", e.started))
		e.failures = 0
		e.external()
	}
}
func (e *engine) submitted(period time.Duration, inferred bool, reply error, priorPending int64) {
	e.owned = reply == nil
	diagnosticEvent(fmt.Sprintf("login_result owned=%t inferred=%t", e.owned, inferred))
	denied := errors.Is(reply, errDenied)
	p, err := e.load()
	if err == nil {
		switch {
		case reply == errBeforeLogin:
			p.PendingUntil = priorPending
		case e.owned:
			p.PendingUntil = 0
		case denied && !e.retiring:
			p.PendingUntil, p.Rejected = 0, true
		default:
			p.PendingUntil = time.Now().Add(time.Minute).Unix()
		}
		err = e.persist(p)
	}
	if err != nil {
		e.note("登录保护状态保存失败，保留已有提交保护")
	}
	if !e.owned {
		e.note(e.timing.summary("登录未完成", e.started))
	}
	if e.retiring {
		e.wantLogout = e.wantLogout || e.owned
		if e.snap.Desired {
			e.schedule(0)
		}
		return
	}
	switch {
	case reply == errBeforeLogin:
		e.fail("等待网络恢复 · 网卡或地址暂不可用", 2*time.Second)
	case denied:
		e.halt("rejected", "登录未通过，已暂停自动提交", false)
	case reply != nil:
		e.fail("登录结果未知，需复核门户", time.Minute)
	default:
		now := time.Now()
		e.timing.submitted, e.beat = now, now.Add(period)
		if inferred {
			e.snap.Heartbeat = ticks(now)
			e.online()
			e.probe = now.Add(12 * time.Second)
		} else {
			e.set("checking", "会话已确认，正在验证出口")
			e.launchProbe(true)
		}
	}
}
func (e *engine) kept(start time.Time, period time.Duration, err error) {
	if e.retiring {
		return
	}
	transient := transientHeartbeat(err)
	// An earlier cancellation may arrive after the NIC notification. Only an
	// explicit negative server result is allowed to invalidate that session.
	if e.paused && e.ctx.Err() != nil && (err == nil || err == errLink || errors.Is(err, context.Canceled) || isCancelledHeartbeat(err) || transient) {
		return
	}
	if e.bindingLost(err) {
		return
	}
	now := time.Now()
	if !e.lost.IsZero() && !start.Before(e.lost) {
		outcome := "确认"
		if transient {
			outcome = "传输未确认"
		} else if err != nil {
			outcome = "失败"
		}
		e.note(fmt.Sprintf("恢复心跳 · 检测中断至本轮开始 %dms · 绑定检查及心跳 %dms · %s", start.Sub(e.lost).Milliseconds(), now.Sub(start).Milliseconds(), outcome))
	}
	if e.paused {
		e.paused, e.probe = false, now
		if err == nil {
			e.set("checking", "原会话心跳已确认，正在验证出口")
		}
	}
	switch {
	case err == nil:
		if e.beatFailures > 0 && e.bad == 0 && e.snap.Since != 0 && e.lost.IsZero() {
			e.online()
		}
		if e.beatFailures > 0 && !e.lost.IsZero() && !e.checking {
			e.probe = now
		}
		e.beatFailures, e.snap.Heartbeat, e.beat = 0, ticks(now), now.Add(period)
		e.repo.log(fmt.Sprintf("校园网心跳确认 · 下次 %d 秒", int(period.Seconds())))
	case !transient:
		delay := time.Duration(-1)
		if !e.lost.IsZero() {
			delay = 0
		}
		e.fail("心跳未确认，重新检查网络", delay)
	case e.beatFailures > 0 && e.bad >= 2:
		e.fail("心跳和公网连续失联，重新核实已配置门户", -1)
	default:
		delay := 3 * time.Second
		if e.beatFailures > 0 {
			delay = 30 * time.Second
		}
		e.beatFailures = min(e.beatFailures+1, 2)
		e.beat = now.Add(delay)
		diagnosticEvent(fmt.Sprintf("heartbeat_retry transport_unconfirmed delay_ms=%d", delay.Milliseconds()))
		e.set("checking", "正在复查心跳")
	}
}
func (e *engine) observe(o observation) {
	if e.retiring || (e.paused && o.binding != errNewBinding) || e.bindingLost(o.binding) {
		return
	}
	if time.Since(o.finished) > observationMaxAge {
		e.probe = time.Now()
		return
	}
	if d := observer.Load(); d != nil && e.active != nil {
		idx := e.active.Device().Index
		d.change(fmt.Sprintf("egress_observation if=%d", idx), fmt.Sprintf("public=%t owned=%t redirected=%t evidence=bound_http_not_cable", o.online, e.owned, o.portal.usable(e.active.Device())))
		if o.online {
			publicObserved(idx, o.finished.Add(-o.elapsed), o.finished)
		}
	}
	now := time.Now()
	if o.online {
		e.bad, e.lastRedirect = 0, time.Time{}
		switch {
		case !e.owned:
			e.external()
			return
		case e.beatFailures == 0:
			e.online()
		case e.firstRecoveryRetry():
			e.beat = now
		}
		e.probe = now.Add(exitDelay(0, 0, o.elapsed))
		return
	}
	e.bad++
	last, count := nextRedirects(e.lastRedirect, o.portal.usable(e.active.Device()), now)
	e.lastRedirect = last
	switch {
	case count >= 2:
		if e.op == none && e.running() && !e.profileChanged {
			e.handoff = o.portal
		}
		e.fail("校园网连续要求重新认证", 0)
	case !e.owned && e.bad >= 2:
		e.fail("外部连接已中断，重新核实已配置门户", -1)
	default:
		e.set("checking", "校园网出口未确认，正在复查")
		e.probe = now.Add(exitDelay(e.bad, count, o.elapsed))
	}
}

func (e *engine) launchProbe(first bool) {
	l, retry := e.active, e.bad > 0
	e.launch(probing, 16*time.Second, func(ctx context.Context) func() {
		start := time.Now()
		o := l.Probe(ctx, first, retry)
		if o.finished.IsZero() {
			o.finished = time.Now()
		}
		o.elapsed = time.Since(start)
		return func() { e.observe(o) }
	})
}

// Run the due work and return its next deadline in one pass. Never compute a
// deadline separately from the conditions that admit that work.
func (e *engine) advance() (next time.Time) {
	now := time.Now()
	if e.paused && e.running() && e.op == none && !e.checking && !e.beat.After(now) &&
		(now.Sub(e.lost) >= 5*time.Minute || e.profileChanged) {
		e.fail("原会话不再适用，重新检查网络", 0)
	}
	// Only the very next dispatch may reuse a redirect. Cleanup clears the
	// cycle, so a cooldown or a pending worker discards it automatically.
	previous := e.handoff
	e.cleanup()
	if e.snap.State == "unsent" && !e.retiring {
		until := e.lost.Add(5 * time.Minute)
		if now.Before(until) {
			return until
		}
		e.lost = time.Time{}
		e.halt("idle", "注销未确认", false)
		e.cleanup()
	}
	if !e.running() {
		return
	}
	now = time.Now()
	due := func(at time.Time) bool {
		if at.IsZero() {
			return false
		}
		if !at.After(now) {
			return true
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
		return false
	}
	if e.active == nil {
		if e.op == none && due(e.wake) {
			e.start(previous)
		}
		return
	}
	if e.paused && (e.op != none || e.checking) {
		return
	}
	if e.op == none && e.owned && due(e.beat) {
		if e.paused {
			e.ctx, e.cancel = context.WithCancel(context.Background())
		}
		l, resume := e.active, e.paused
		e.beat = time.Time{}
		e.launch(keeping, 16*time.Second, func(ctx context.Context) func() {
			start := time.Now()
			period, err := l.Keep(ctx, resume)
			return func() { e.kept(start, period, err) }
		})
	}
	if !e.checking && !e.paused && due(e.probe) {
		e.launchProbe(false)
	}
	return
}
func (e *engine) loop(ctx context.Context, wake <-chan uint32) {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	stop := ctx.Done()
	for {
		d := e.advance()
		if e.stopping && !e.retiring {
			return
		}
		var tick <-chan time.Time
		if !d.IsZero() {
			timer.Reset(time.Until(d))
			tick = timer.C
		}
		select {
		case <-stop:
			stop = nil
			e.stopping = true
			e.snap.Desired = false
			if e.snap.State == "unsent" {
				e.halt("idle", "注销未确认", false)
			} else {
				e.retire(true)
			}
		case idx := <-e.interfaceWake:
			e.networkChanged(idx, false)
			sampleInterface(idx)
		case idx := <-wake:
			e.networkChanged(idx, true)
		case c := <-e.commands:
			startCmd := time.Now()
			traceEvent(c.req, "actor_begin", startCmd, startCmd.Sub(c.req.received).Milliseconds())
			msg := "后台正在停止"
			if !e.stopping {
				msg = e.command(c.req)
			}
			s := e.read(c.req.Token)
			s.Error = msg
			c.reply <- s
			traceEvent(c.req, "actor_reply", time.Now(), time.Since(startCmd).Milliseconds())
		case apply := <-e.settled:
			apply()
		case <-tick:
		}
	}
}

// Never log free-form errors, server responses, IP addresses or query strings.
func admissionReason(err error) string {
	switch err.Error() {
	case "portal/changed", "portal/address_mismatch", "portal/invalid_or_unavailable", "portal/endpoint_not_approved", "portal/enriched_portal_unavailable", "portal/missing_user_ip", "ticket/missing_user_ip", "ticket/failed", "negotiation/failed", "binding/changed", "recovery/portal_missing":
		return err.Error()
	}
	return "other"
}
