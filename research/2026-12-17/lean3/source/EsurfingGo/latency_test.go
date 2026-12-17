package main

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestConfirmationCost(t *testing.T) {
	for _, ms := range []int{30, 300, 6000} {
		synctest.Test(t, func(t *testing.T) {
			for _, parallel := range []bool{true, false} {
				var calls atomic.Int32
				check := func(c context.Context) bool {
					calls.Add(1)
					select {
					case <-c.Done():
						return false
					case <-time.After(time.Duration(ms) * time.Millisecond):
						return true
					}
				}
				backup := func(c context.Context) bool { calls.Add(1); time.Sleep(40 * time.Millisecond); return true }
				start := time.Now()
				ok, _ := probeWithDelay(t.Context(), parallel, check, backup, nil, 150*time.Millisecond)
				synctest.Wait()
				t.Log(ms, parallel, time.Since(start), calls.Load())
				if !ok || (!parallel && ms == 30 && calls.Load() != 1) {
					t.Fatal("backup policy")
				}
			}
		})
	}
}
func BenchmarkBinding(b *testing.B) {
	list, _ := net.Interfaces()
	if len(list) == 0 {
		b.Skip()
	}
	name := ""
	for _, nic := range list {
		if nic.Flags&net.FlagUp != 0 && nic.Flags&net.FlagLoopback == 0 {
			name = nic.Name
			break
		}
	}
	if name == "" {
		b.Skip("no usable non-loopback interface")
	}
	for _, old := range []bool{true, false} {
		label := "single"
		if old {
			label = "double"
		}
		b.Run(label, func(b *testing.B) {
			for b.Loop() {
				if _, e := bindingFor(name); e != nil {
					b.Skip()
				}
				if old {
					net.InterfaceByName(name)
				}
			}
		})
	}
}
