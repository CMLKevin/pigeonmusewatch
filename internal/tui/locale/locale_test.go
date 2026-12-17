package locale

import (
	"regexp"
	"strings"
	"testing"
)

var rePrintfVerb = regexp.MustCompile(`%(?:%|[-+#0 ]*(?:\d+|\*)?(?:\.(?:\d+|\*))?[vTtbcdoqxXUeEfFgGsp])`)

func extractFormatVerbs(s string) []string {
	matches := rePrintfVerb.FindAllString(s, -1)
	var verbs []string
	for _, m := range matches {
		if m == "%%" {
			continue
		}
		verbs = append(verbs, m)
	}
	return verbs
}

func TestLocaleCatalogCompleteness(t *testing.T) {
	catalogs := Catalogs()
	en, okEN := catalogs[LangEN]
	zh, okZH := catalogs[LangZH]
	if !okEN || !okZH {
		t.Fatalf("expected both %q and %q catalogs to exist", LangEN, LangZH)
	}
	if len(en) == 0 {
		t.Fatalf("English catalog is empty")
	}

	// Verify EN and ZH define the exact same key set.
	for k := range en {
		if _, exists := zh[k]; !exists {
			t.Errorf("key %q defined in EN but missing in ZH", k)
		}
	}
	for k := range zh {
		if _, exists := en[k]; !exists {
			t.Errorf("key %q defined in ZH but missing in EN", k)
		}
	}

	// Verify no empty/whitespace strings and matching printf format verbs across locales.
	for lang, cat := range catalogs {
		for k, val := range cat {
			if strings.TrimSpace(val) == "" {
				t.Errorf("locale %q has empty string for key %q", lang, k)
			}
		}
	}

	for k, enVal := range en {
		zhVal, exists := zh[k]
		if !exists {
			continue
		}
		enVerbs := extractFormatVerbs(enVal)
		zhVerbs := extractFormatVerbs(zhVal)
		if len(enVerbs) != len(zhVerbs) {
			t.Errorf("key %q format verb count mismatch: EN=%v ZH=%v", k, enVerbs, zhVerbs)
			continue
		}
		for i := range enVerbs {
			if enVerbs[i] != zhVerbs[i] {
				t.Errorf("key %q format verb #%d mismatch: EN=%q ZH=%q", k, i, enVerbs[i], zhVerbs[i])
			}
		}
	}
}

func TestParseLang(t *testing.T) {
	tests := []struct {
		in     string
		want   Lang
		wantOK bool
	}{
		{"en", LangEN, true},
		{"EN", LangEN, true},
		{"  En ", LangEN, true},
		{"zh", LangZH, true},
		{"ZH", LangZH, true},
		{"zh-CN", LangZH, true},
		{"zh-cn", LangZH, true},
		{"  ZH-CN  ", LangZH, true},
		{"", "", false},
		{"fr", "", false},
		{"ja", "", false},
		{"zh_CN.UTF-8", "", false},
		{"invalid", "", false},
	}

	for _, tc := range tests {
		got, ok := ParseLang(tc.in)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("ParseLang(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestResolvePrecedence(t *testing.T) {
	tests := []struct {
		name string
		in   ResolveInput
		want Lang
	}{
		{
			name: "flag beats everything",
			in:   ResolveInput{FlagLang: "en", EnvPMWLang: "zh", ConfigLang: "zh-CN", LCAll: "zh_CN.UTF-8"},
			want: LangEN,
		},
		{
			name: "flag zh-CN case insensitive",
			in:   ResolveInput{FlagLang: "ZH-cn", EnvPMWLang: "en"},
			want: LangZH,
		},
		{
			name: "invalid flag falls through to PMW_LANG",
			in:   ResolveInput{FlagLang: "bogus", EnvPMWLang: "zh", ConfigLang: "en"},
			want: LangZH,
		},
		{
			name: "PMW_LANG beats config and locale",
			in:   ResolveInput{EnvPMWLang: "en", ConfigLang: "zh", LCAll: "zh_CN.UTF-8"},
			want: LangEN,
		},
		{
			name: "invalid PMW_LANG falls through to config",
			in:   ResolveInput{EnvPMWLang: "klingon", ConfigLang: "zh-CN", LangEnv: "en_US.UTF-8"},
			want: LangZH,
		},
		{
			name: "config beats system locale",
			in:   ResolveInput{ConfigLang: "en", LCAll: "zh_CN.UTF-8"},
			want: LangEN,
		},
		{
			name: "invalid config falls through to system locale",
			in:   ResolveInput{ConfigLang: "bad", LangEnv: "zh_CN.UTF-8"},
			want: LangZH,
		},
		{
			name: "LC_ALL zh selects zh over LANG en",
			in:   ResolveInput{LCAll: "zh_CN.UTF-8", LangEnv: "en_US.UTF-8"},
			want: LangZH,
		},
		{
			name: "LC_ALL en overrides LANG zh",
			in:   ResolveInput{LCAll: "en_US.UTF-8", LangEnv: "zh_CN.UTF-8"},
			want: LangEN,
		},
		{
			name: "LC_MESSAGES zh selects zh over LANG en",
			in:   ResolveInput{LCMessages: "zh_Hans_CN.UTF-8", LangEnv: "en_US.UTF-8"},
			want: LangZH,
		},
		{
			name: "LC_MESSAGES C overrides LANG zh",
			in:   ResolveInput{LCMessages: "C", LangEnv: "zh_CN.UTF-8"},
			want: LangEN,
		},
		{
			name: "LANG zh_TW selects zh",
			in:   ResolveInput{LangEnv: "zh_TW.UTF-8"},
			want: LangZH,
		},
		{
			name: "LANG zh uppercase selects zh",
			in:   ResolveInput{LangEnv: "ZH"},
			want: LangZH,
		},
		{
			name: "all empty falls back to en",
			in:   ResolveInput{},
			want: LangEN,
		},
		{
			name: "all invalid falls back to en",
			in:   ResolveInput{FlagLang: "xx", EnvPMWLang: "yy", ConfigLang: "zz", LangEnv: "fr_FR.UTF-8"},
			want: LangEN,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Resolve(tc.in); got != tc.want {
				t.Errorf("Resolve(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestResolveFromEnv(t *testing.T) {
	t.Setenv("PMW_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "zh_CN.UTF-8")

	if got := ResolveFromEnv("", ""); got != LangZH {
		t.Fatalf("expected LangZH from LANG=zh_CN.UTF-8, got %q", got)
	}
	if got := ResolveFromEnv("en", ""); got != LangEN {
		t.Fatalf("expected flag en to override LANG, got %q", got)
	}

	t.Setenv("PMW_LANG", "en")
	if got := ResolveFromEnv("invalid", "zh"); got != LangEN {
		t.Fatalf("expected PMW_LANG=en to win over config=zh when flag is invalid, got %q", got)
	}
}
