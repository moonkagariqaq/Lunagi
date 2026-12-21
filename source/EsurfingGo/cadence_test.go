package main

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestConfirmationUsesBackup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		ok := waitOnline(t.Context(), func() bool {
			ok, _ := probeExit(t.Context(), true, func(context.Context) bool { return false }, func(context.Context) bool { calls.Add(1); return true }, nil)
			return ok
		}, func() bool { return true })
		if !ok || calls.Load() != 1 {
			t.Fatal(ok, calls.Load())
		}
	})
}
