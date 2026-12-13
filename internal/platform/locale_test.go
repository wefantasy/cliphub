package platform

import "testing"

func TestNormalizeLanguage(t *testing.T) {
	cases := map[string]string{
		"zh-Hans-CN":  LanguageSimplifiedChinese,
		"zh_CN.UTF-8": LanguageSimplifiedChinese,
		"zh-TW":       LanguageSimplifiedChinese,
		"ZH":          LanguageSimplifiedChinese,
		"en-US":       LanguageEnglish,
		"ja_JP@euro":  LanguageEnglish,
		"":            LanguageEnglish,
		"zhuang":      LanguageEnglish,
	}
	for in, want := range cases {
		if got := NormalizeLanguage(in); got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEnvLocalesPriorityAndNeutral(t *testing.T) {
	t.Setenv("LANGUAGE", "")
	t.Setenv("LC_ALL", "C")
	t.Setenv("LC_MESSAGES", "zh_CN.UTF-8")
	t.Setenv("LANG", "en_US.UTF-8")
	got := envLocales()
	if len(got) != 2 || got[0] != "zh_CN.UTF-8" || got[1] != "en_US.UTF-8" {
		t.Fatalf("envLocales() = %v", got)
	}
}
