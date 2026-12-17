package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceName = "LunagiSingle"
const pipeRoot = "\\\\.\\pipe\\Lunagi.Single."

type service struct{}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--read-wan" {
		name := os.Args[2]
		if name == "-" {
			name = ""
		}
		raw, err := base64.StdEncoding.DecodeString(name)
		if err != nil || len(raw) > 512 {
			os.Exit(2)
		}
		fmt.Print(manualWAN(string(raw)))
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--service" {
		if svc.Run(serviceName, service{}) != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--foreground" {
		pid, err := strconv.ParseUint(os.Args[2], 10, 32)
		if err != nil || pid == 0 {
			os.Exit(2)
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if err != nil {
			os.Exit(3)
		}
		defer windows.CloseHandle(h)
		host, err := startHost(false, false, true, fmt.Sprintf("Local.%d", pid))
		if err != nil {
			os.Exit(4)
		}
		go func() { _, _ = windows.WaitForSingleObject(h, windows.INFINITE); host.cancel() }()
		<-host.ctx.Done()
		if !host.close() {
			os.Exit(5)
		}
		return
	}
	os.Exit(2)
}

func (service) Execute(args []string, control <-chan svc.ChangeRequest, send chan<- svc.Status) (bool, uint32) {
	started := time.Now()
	send <- svc.Status{State: svc.StartPending, WaitHint: 15000}
	reason, _ := svc.DynamicStartReason()
	boot := reason&(svc.StartReasonAuto|svc.StartReasonDelayedAuto) != 0 && reason&svc.StartReasonRestartOnFailure == 0
	h, err := startHost(true, boot, len(args) > 1 && args[1] == "await-ui", "Control")
	if err != nil {
		return true, 1
	}
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPowerEvent}
	send <- running
	if d := observer.Load(); d != nil {
		d.event(started, "SCM start_pending")
		d.event(time.Now(), fmt.Sprintf("SCM running pipe_ready=true startup_ms=%d", time.Since(started).Milliseconds()))
	}
	failed := false
	// Queue an actual resume even if an unrelated address filled the mailbox.
	// Keeping it as a select arm never blocks the SCM stop/control handler.
	var resume chan<- uint32
loop:
	for {
		select {
		case resume <- 0:
			resume = nil
		case <-h.ctx.Done():
			failed = true
			break loop
		case m, ok := <-control:
			if !ok {
				break loop
			}
			switch m.Cmd {
			case svc.Stop, svc.Shutdown:
				break loop
			case svc.Interrogate:
				send <- running
			case svc.PowerEvent:
				if m.EventType == 7 || m.EventType == 18 {
					resume = h.wake
				}
			}
		}
	}
	send <- svc.Status{State: svc.StopPending, WaitHint: 26000}
	diagnosticEvent("SCM stop_pending")
	if !h.close() || failed {
		diagnosticEvent("SCM stopping_failed")
		return true, 2
	}
	diagnosticEvent("SCM handler_exiting orderly=true")
	return false, 0
}

// The RC16 installation is not upgraded in place. Do not run two automatic owners.
func inactive(name string) bool {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(m)
	s, err := windows.OpenService(m, windows.StringToUTF16Ptr(name), windows.SERVICE_QUERY_STATUS)
	if err == windows.ERROR_SERVICE_DOES_NOT_EXIST {
		return true
	}
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(s)
	status, err := (&mgr.Service{Handle: s}).Query()
	return err == nil && status.State == svc.Stopped
}

type host struct {
	e                       *engine
	local                   bool
	ctx                     context.Context
	cancel                  context.CancelFunc
	wake                    chan uint32
	stopped                 chan struct{}
	pipe                    net.Listener
	singleton               windows.Handle
	notify, interfaceNotify windows.Handle
}

// Coalesce native notifications; an OS callback must never wait for the actor.
func offerHint[T any](to chan<- T, value T) {
	select {
	case to <- value:
	default:
	}
}
func startHost(machine, boot, deferStart bool, name string) (*host, error) {
	if !inactive("LunagiWyuRC") || !machine && !inactive(serviceName) {
		return nil, errors.New("service conflict")
	}
	guard, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("Global\\Lunagi.Single.Owner"))
	if err != nil {
		if guard != 0 {
			windows.CloseHandle(guard)
		}
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			windows.CloseHandle(guard)
		}
	}()
	store, err := newDisk(machine)
	if err != nil {
		return nil, err
	}
	observer.Store(newDiagnostic(store.history))
	diagnosticEvent(fmt.Sprintf("host_start machine=%t boot=%t defer_start=%t", machine, boot, deferStart))
	e, err := newEngine(store, new(recentPeers).openCampus, machine, boot, deferStart)
	if err != nil {
		return nil, err
	}
	// Grant the owner read/write data without FILE_CREATE_PIPE_INSTANCE in service mode.
	right := "0x12019b"
	if !machine {
		right = "GA"
	}
	acl := "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;LS)(A;;" + right + ";;;" + store.owner + ")"
	l, err := winio.ListenPipe(pipeRoot+name, &winio.PipeConfig{SecurityDescriptor: acl, InputBufferSize: 65536, OutputBufferSize: 65536})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &host{e: e, local: !machine, ctx: ctx, cancel: cancel, wake: make(chan uint32, 1), stopped: make(chan struct{}), pipe: l, singleton: guard}
	// A DHCP change wakes a delayed retry or a stale session. The callback
	// never mutates protocol state or performs network I/O.
	wake := h.wake
	notify := windows.NewCallback(func(_ uintptr, row *windows.MibUnicastIpAddressRow, _ uintptr) uintptr {
		if row != nil && row.InterfaceIndex != 0 {
			offerHint(wake, row.InterfaceIndex)
		}
		return 0
	})
	_ = windows.NotifyUnicastIpAddressChange(windows.AF_INET, notify, nil, false, &h.notify)
	// Cache no OS row pointer. A full channel coalesces bursts; the existing
	// two-second local fallback also covers dropped or unsupported notifications.
	hints := e.interfaceWake
	onInterface := windows.NewCallback(func(_ uintptr, row *windows.MibIpInterfaceRow, _ uintptr) uintptr {
		if row != nil && row.InterfaceIndex != 0 {
			offerHint(hints, row.InterfaceIndex)
		}
		return 0
	})
	_ = windows.NotifyIpInterfaceChange(windows.AF_INET, onInterface, nil, false, &h.interfaceNotify)
	ready = true
	go func() { defer close(h.stopped); e.loop(ctx, h.wake) }()
	go h.serve()
	return h, nil
}
func (h *host) close() bool {
	h.cancel()
	for _, n := range []windows.Handle{h.interfaceNotify, h.notify} {
		if n != 0 {
			_ = windows.CancelMibChangeNotify2(n)
		}
	}
	_ = h.pipe.Close()
	select {
	case <-h.stopped:
		windows.CloseHandle(h.singleton)
		return true
	case <-time.After(24 * time.Second):
		return false
	}
}
func (h *host) serve() {
	n := make(chan struct{}, 6)
	for {
		c, err := h.pipe.Accept()
		if err != nil {
			h.cancel()
			return
		}
		select {
		case n <- struct{}{}:
			go func() { defer func() { <-n }(); defer c.Close(); h.exchange(c) }()
		default:
			_ = c.Close()
		}
	}
}
func (h *host) exchange(c net.Conn) {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	line, err := bufio.NewReaderSize(c, 64<<10).ReadSlice('\n')
	if err != nil {
		return
	}
	var req request
	err = json.Unmarshal(line, &req)
	clear(line)
	if err != nil {
		return
	}
	req.received = time.Now()
	traceEvent(req, "pipe_received", req.received, 0)
	if req.Action == "quit" && h.local {
		_ = json.NewEncoder(c).Encode(snapshot{Version: release})
		h.cancel()
		return
	}
	reply := make(chan snapshot, 1)
	ctx, cancel := context.WithTimeout(h.ctx, 4*time.Second)
	defer cancel()
	select {
	case <-ctx.Done():
		return
	case h.e.commands <- call{req: req, reply: reply}:
	}
	select {
	case <-ctx.Done():
	case s := <-reply:
		_ = json.NewEncoder(c).Encode(s)
	}
}
