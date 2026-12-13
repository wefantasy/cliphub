package platform

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestWaitForModifiersReleaseImmediate(t *testing.T) {
	start := time.Now()
	err := waitForModifiersRelease(context.Background(), func() bool { return false }, 200*time.Millisecond, 5*time.Millisecond, 30*time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if elapsed := time.Since(start); elapsed >= 25*time.Millisecond {
		t.Fatalf("expected immediate return without settle delay, took %v", elapsed)
	}
}

func TestWaitForModifiersReleasePollsAndSettles(t *testing.T) {
	var checks atomic.Int32
	isHeld := func() bool {
		return checks.Add(1) <= 2
	}
	settle := 20 * time.Millisecond
	start := time.Now()
	err := waitForModifiersRelease(context.Background(), isHeld, 200*time.Millisecond, 5*time.Millisecond, settle)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if checks.Load() < 3 {
		t.Fatalf("expected polling until release, checks=%d", checks.Load())
	}
	if elapsed := time.Since(start); elapsed < settle {
		t.Fatalf("expected settle delay >= %v, took %v", settle, elapsed)
	}
}

func TestWaitForModifiersReleaseTimeoutProceeds(t *testing.T) {
	start := time.Now()
	timeout := 30 * time.Millisecond
	err := waitForModifiersRelease(context.Background(), func() bool { return true }, timeout, 5*time.Millisecond, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("expected nil on timeout fallback, got %v", err)
	}
	if elapsed := time.Since(start); elapsed < timeout {
		t.Fatalf("returned before timeout %v (elapsed=%v)", timeout, elapsed)
	}
}

func TestWaitForModifiersReleaseCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(15 * time.Millisecond)
		cancel()
	}()
	err := waitForModifiersRelease(ctx, func() bool { return true }, time.Second, 5*time.Millisecond, 20*time.Millisecond)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
