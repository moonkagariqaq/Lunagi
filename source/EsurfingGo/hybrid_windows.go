package main

import (
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// No polling, helper process, historical event replay or system configuration.
// Subscribe while the service is alive; a true cold boot creates a fresh owner
// through the existing startup path instead.
func watchHybridBoot(to chan<- time.Time) func() {
	dll := windows.NewLazySystemDLL("wevtapi.dll")
	sub, render, closeEvent := dll.NewProc("EvtSubscribe"), dll.NewProc("EvtRender"), dll.NewProc("EvtClose")
	if sub.Find() != nil || render.Find() != nil || closeEvent.Find() != nil {
		return func() {}
	}
	system, _ := windows.UTF16PtrFromString("System")
	query, _ := windows.UTF16PtrFromString("*[System[Provider[@Name='Microsoft-Windows-Kernel-Boot'] and EventID=27]]")
	cb := windows.NewCallback(func(action uint32, _ uintptr, event uintptr) uintptr {
		if action != 1 || event == 0 {
			return 0
		} // EvtSubscribeActionDeliver
		var buf [4096]uint16
		var used, props uint32
		ok, _, _ := render.Call(0, event, 1, uintptr(len(buf)*2), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
		if ok != 0 && used > 0 && used%2 == 0 && used <= uint32(len(buf)*2) {
			if at := hybridBootAt(windows.UTF16ToString(buf[:used/2])); !at.IsZero() {
				offerHint(to, at)
			}
		}
		return 0
	})
	h, _, _ := sub.Call(0, 0, uintptr(unsafe.Pointer(system)), uintptr(unsafe.Pointer(query)), 0, 0, cb, 1) // EvtSubscribeToFutureEvents
	runtime.KeepAlive(system)
	runtime.KeepAlive(query)
	if h == 0 {
		diagnosticEvent("hybrid_boot subscription_unavailable")
		return func() {}
	}
	return func() { closeEvent.Call(h) }
}
