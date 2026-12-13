//go:build linux

package platform

func systemLocales() []string {
	return envLocales()
}
