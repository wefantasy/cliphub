//go:build darwin

package platform

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework AppKit

#import <Cocoa/Cocoa.h>
#import <AppKit/AppKit.h>
#include <unistd.h>

static int cliphubFrontmostPID(void) {
	@autoreleasepool {
		NSRunningApplication *app = [[NSWorkspace sharedWorkspace] frontmostApplication];
		return app == nil ? 0 : (int)[app processIdentifier];
	}
}

static int cliphubActivatePIDOnMain(pid_t pid) {
	NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
	if (app == nil || [app isTerminated]) {
		return 0;
	}
	if (@available(macOS 14.0, *)) {
		// macOS 14+ cooperative activation: the active app (us) hands activation over explicitly.
		[NSApp yieldActivationToApplication:app];
		return [app activateWithOptions:NSApplicationActivateAllWindows] ? 1 : 0;
	}
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	return [app activateWithOptions:NSApplicationActivateIgnoringOtherApps] ? 1 : 0;
#pragma clang diagnostic pop
}

static int cliphubActivatePID(int pid) {
	__block int ok = 0;
	if ([NSThread isMainThread]) {
		@autoreleasepool {
			ok = cliphubActivatePIDOnMain((pid_t)pid);
		}
		return ok;
	}
	dispatch_sync(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			ok = cliphubActivatePIDOnMain((pid_t)pid);
		}
	});
	return ok;
}
*/
import "C"

import (
	"context"
	"fmt"
	"os"
	"time"
)

const darwinActivateTimeout = 500 * time.Millisecond

// ActivateApp re-activates the application identified by app.PID and waits until it is frontmost,
// so a simulated paste that follows is delivered to it rather than to ClipHub.
func (p *DarwinSystemProvider) ActivateApp(ctx context.Context, app *ActiveAppInfo) error {
	if app == nil || app.PID <= 0 || app.PID == os.Getpid() {
		return nil
	}
	if C.cliphubActivatePID(C.int(app.PID)) == 0 {
		return fmt.Errorf("activate app pid %d: not running or refused", app.PID)
	}
	deadline := time.Now().Add(darwinActivateTimeout)
	for int(C.cliphubFrontmostPID()) != app.PID {
		if time.Now().After(deadline) {
			return fmt.Errorf("activate app pid %d: timed out waiting for focus", app.PID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}
