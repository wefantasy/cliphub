//go:build darwin

package platform

/*
#cgo LDFLAGS: -framework CoreFoundation

#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>
#include <string.h>

// cliphubPreferredLanguage copies the user's first preferred UI language (e.g. "zh-Hans-CN")
// into buf. Returns 1 on success.
static int cliphubPreferredLanguage(char *buf, int size) {
	CFArrayRef langs = CFLocaleCopyPreferredLanguages();
	if (langs == NULL) return 0;
	int ok = 0;
	if (CFArrayGetCount(langs) > 0) {
		CFStringRef first = (CFStringRef)CFArrayGetValueAtIndex(langs, 0);
		ok = CFStringGetCString(first, buf, size, kCFStringEncodingUTF8) ? 1 : 0;
	}
	CFRelease(langs);
	return ok;
}
*/
import "C"

import "unsafe"

func systemLocales() []string {
	var out []string
	buf := make([]byte, 128)
	if C.cliphubPreferredLanguage((*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf))) == 1 {
		out = append(out, C.GoString((*C.char)(unsafe.Pointer(&buf[0]))))
	}
	// Environment variables are only a fallback: app bundles launched from Finder don't get LANG.
	return append(out, envLocales()...)
}
