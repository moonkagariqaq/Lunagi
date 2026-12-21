package main

import (
	"fmt"
	"time"
)

// One record per admission, written serially by opening, submitting and
// the owner after each result channel returns. No URLs or server text.
type authTiming struct {
	address                                                    time.Duration
	router, portal, negotiation, ticket, retry, login, confirm time.Duration
	submitted                                                  time.Time
	attempts, tickets                                          int
	source, reasons, discovery                                 string
}

func (t authTiming) summary(outcome string, started time.Time) string {
	end := time.Now()
	var verify time.Duration
	if !t.submitted.IsZero() {
		verify = end.Sub(t.submitted)
	}
	if t.reasons == "" {
		t.reasons = "无"
	}
	return fmt.Sprintf("认证耗时(ms) %s 总计=%d 路由=%d HTTP发现=%d 门户=%d 协商=%d 取票=%d 轮数=%d 重试等待=%d 登录=%d 补确认=%d 等待出网=%d 取票次数=%d 重试因=%s 地址来源=%s 发现依据=%s",
		outcome, end.Sub(started).Milliseconds(), t.router.Milliseconds(), t.address.Milliseconds(),
		t.portal.Milliseconds(), t.negotiation.Milliseconds(), t.ticket.Milliseconds(), t.attempts, t.retry.Milliseconds(), t.login.Milliseconds(), t.confirm.Milliseconds(), verify.Milliseconds(), t.tickets, t.reasons, t.source, t.discovery)
}
