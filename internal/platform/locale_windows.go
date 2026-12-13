//go:build windows

package platform

import "golang.org/x/sys/windows"

func systemLocales() []string {
	var out []string
	if langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil {
		out = append(out, langs...)
	}
	return append(out, envLocales()...)
}
