package platform

import (
	"os"
	"strings"
)

// Supported UI languages (must match the frontend locales).
const (
	LanguageEnglish           = "en"
	LanguageSimplifiedChinese = "zh-CN"
)

// SystemLanguage returns the supported UI language that best matches the OS user interface
// language, falling back to English.
func SystemLanguage() string {
	for _, tag := range systemLocales() {
		if strings.TrimSpace(tag) != "" {
			return NormalizeLanguage(tag)
		}
	}
	return LanguageEnglish
}

// NormalizeLanguage maps a BCP 47 / POSIX locale tag (e.g. "zh-Hans-CN", "zh_CN.UTF-8",
// "en-US") to a supported UI language.
func NormalizeLanguage(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(t, ".@"); i >= 0 {
		t = t[:i]
	}
	t = strings.ReplaceAll(t, "_", "-")
	if t == "zh" || strings.HasPrefix(t, "zh-") {
		return LanguageSimplifiedChinese
	}
	return LanguageEnglish
}

// envLocales returns locale tags from POSIX environment variables in priority order,
// skipping the neutral "C"/"POSIX" locales.
func envLocales() []string {
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || v == "C" || v == "POSIX" || strings.HasPrefix(v, "C.") {
			return
		}
		out = append(out, v)
	}
	for _, part := range strings.Split(os.Getenv("LANGUAGE"), ":") {
		add(part)
	}
	add(os.Getenv("LC_ALL"))
	add(os.Getenv("LC_MESSAGES"))
	add(os.Getenv("LANG"))
	return out
}
