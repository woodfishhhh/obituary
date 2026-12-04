package i18n

import "testing"

func TestResolveLanguage(t *testing.T) {
	getenv := func(string) string { return "" }
	for _, tc := range []struct {
		setting, system string
		want            Language
	}{
		{Auto, "zh-CN", Chinese}, {Auto, "zh-Hans-CN", Chinese}, {Auto, "zh-SG", Chinese},
		{Auto, "zh-TW", TraditionalChinese}, {Auto, "zh-HK", TraditionalChinese},
		{Auto, "zh-MO", TraditionalChinese}, {Auto, "ZH-Hant-HK", TraditionalChinese},
		{Auto, "zh-Hant", TraditionalChinese},
		{Auto, "ja", Japanese}, {Auto, "ja-JP", Japanese}, {Auto, "ja_JP.UTF-8", Japanese},
		{Auto, "en-US", English}, {Auto, "", English},
		{Auto, "ko", English}, {Auto, "es", English}, {Auto, "fr", English},
		{Auto, "de", English}, {Auto, "pt-BR", English}, {Auto, "ru", English},
		{"en", "zh-CN", English}, {"zh-CN", "en-US", Chinese},
		{"zh-TW", "en-US", TraditionalChinese}, {"ja", "en-US", Japanese},
	} {
		t.Run(tc.setting+"/"+tc.system, func(t *testing.T) {
			calls := 0
			got := ResolveWith(tc.setting, getenv, func() string { calls++; return tc.system })
			if got != tc.want || (calls == 1) != (tc.setting == Auto) {
				t.Fatalf("language=%s system calls=%d", got, calls)
			}
		})
	}
}

func TestResolveWithPrecedenceAndFallback(t *testing.T) {
	values := map[string]string{"OBIT_LANG": "en", "LC_ALL": "zh-CN"}
	getenv := func(name string) string { return values[name] }
	if got := ResolveWith("zh-CN", getenv, func() string { return "zh-CN" }); got != English {
		t.Fatalf("OBIT_LANG did not win: %s", got)
	}
	values["OBIT_LANG"] = ""
	if got := ResolveWith("zh-CN", getenv, func() string { return "en-US" }); got != Chinese {
		t.Fatalf("config did not win: %s", got)
	}
	if got := ResolveWith(Auto, func(name string) string {
		if name == "LC_ALL" {
			return "C"
		}
		if name == "LC_MESSAGES" {
			return "POSIX"
		}
		return "ko-KR"
	}, func() string { return "fr-FR" }); got != English {
		t.Fatalf("unsupported locales did not fall back to English: %s", got)
	}
	if got := ResolveWith(Auto, func(name string) string {
		if name == "LANG" {
			return "ja_JP.UTF-8"
		}
		return ""
	}, func() string { return "zh-CN" }); got != Japanese {
		t.Fatalf("LANG=ja_JP.UTF-8 did not resolve to ja: %s", got)
	}
	if got := ResolveWith(Auto, func(name string) string {
		if name == "OBIT_LANG" {
			return "zh-Hant"
		}
		return ""
	}, func() string { return "en-US" }); got != TraditionalChinese {
		t.Fatalf("OBIT_LANG=zh-Hant did not resolve to zh-TW: %s", got)
	}
}
