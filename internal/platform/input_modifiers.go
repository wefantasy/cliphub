package platform

import (
	"context"
	"time"
)

const (
	defaultModifierReleaseTimeout = 600 * time.Millisecond
	defaultModifierPollInterval   = 10 * time.Millisecond
	defaultModifierSettleDelay    = 15 * time.Millisecond
)

// waitForModifiersRelease polls isHeld until no physical modifier (or target) key is pressed,
// preventing a synthetic shortcut (e.g. Cmd+V / Ctrl+V) posted right after a global hotkey
// from colliding with keys the user has not finished releasing.
// Returns immediately with zero delay when isHeld() is already false, and returns nil on timeout
// so the caller still attempts the synthetic keystroke.
func waitForModifiersRelease(
	ctx context.Context,
	isHeld func() bool,
	timeout, pollInterval, settleDelay time.Duration,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if isHeld == nil || !isHeld() {
		return nil
	}
	if timeout <= 0 {
		timeout = defaultModifierReleaseTimeout
	}
	if pollInterval <= 0 {
		pollInterval = defaultModifierPollInterval
	}

	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for isHeld() {
		if time.Now().After(deadline) {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}

	// Allow the foreground app to finish processing physical modifier-up events before posting.
	if settleDelay > 0 {
		timer := time.NewTimer(settleDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return ctx.Err()
}
