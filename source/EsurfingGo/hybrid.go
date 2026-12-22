package main

import (
	"encoding/xml"
	"strconv"
	"strings"
	"time"
)

// Accept only a typed, time-stamped hybrid boot from the Windows System log.
// Absence, an ordinary wake, and a stale notification change nothing.
func hybridBootAt(raw string) time.Time {
	var row struct {
		System struct {
			Provider struct {
				Name string `xml:"Name,attr"`
			}
			ID          int `xml:"EventID"`
			TimeCreated struct {
				At time.Time `xml:"SystemTime,attr"`
			}
		}
		Data []struct {
			Name  string `xml:"Name,attr"`
			Value string `xml:",chardata"`
		} `xml:"EventData>Data"`
	}
	if xml.Unmarshal([]byte(raw), &row) != nil || row.System.Provider.Name != "Microsoft-Windows-Kernel-Boot" || row.System.ID != 27 {
		return time.Time{}
	}
	for _, d := range row.Data {
		if d.Name == "BootType" {
			v, err := strconv.ParseUint(strings.TrimSpace(d.Value), 0, 32)
			if err == nil && v == 1 {
				return row.System.TimeCreated.At
			}
			break
		}
	}
	return time.Time{}
}

const hybridWindow = 2 * time.Minute

func (e *engine) canRefreshHybrid(at, now time.Time) bool {
	return !at.IsZero() && !at.After(now) && now.Sub(at) <= hybridWindow &&
		e.running() && e.owned && e.active != nil && !e.profileChanged &&
		e.current.Automatic && e.current.Remember && !e.current.ManualStop &&
		!e.current.Rejected && !e.current.Router && e.current.PendingUntil == 0 &&
		e.snap.Since > 0 && e.snap.Since < ticks(at)
}

// The marker belongs to the current cycle only. Never end a new session that
// was established while Windows was publishing the boot event.
func (e *engine) hybridWake(at time.Time) {
	now := time.Now()
	if !e.canRefreshHybrid(at, now) || !at.After(e.hybridAt) {
		return
	}
	e.hybridAt = at
	e.beat = now
	diagnosticEvent("hybrid_boot old_session_verify")
}
