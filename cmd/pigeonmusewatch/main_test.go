package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/tui/locale"
)

func TestPreScanLangFlag(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"--lang", "zh"}, "zh"},
		{[]string{"--lang=zh-CN"}, "zh-CN"},
		{[]string{"-lang", "zh"}, "zh"},
		{[]string{"-lang=en"}, "en"},
		{[]string{"--help", "--lang", "zh"}, "zh"},
		{[]string{"--lang", "en", "--lang", "zh-CN"}, "zh-CN"},
		{[]string{"--", "--lang", "zh"}, ""},
		{[]string{"--version"}, ""},
	}
	for _, tc := range tests {
		if got := preScanLangFlag(tc.args); got != tc.want {
			t.Errorf("preScanLangFlag(%v) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestLocalizedUsageOutput(t *testing.T) {
	for _, tc := range []struct {
		lang     locale.Lang
		contains []string
	}{
		{locale.LangEN, []string{"Usage: pigeonmusewatch", "Options:", "--lang", "--log-dir", "--stale-after", "--version"}},
		{locale.LangZH, []string{"用法: pigeonmusewatch", "选项:", "--lang", "界面语言", "默认"}},
	} {
		loc := locale.New(tc.lang)
		fs := flag.NewFlagSet("pigeonmusewatch", flag.ContinueOnError)
		fs.String("log-dir", "/tmp/logs", loc.T(locale.KeyCLIFlagLogDir))
		fs.Duration("stale-after", 15*time.Second, loc.T(locale.KeyCLIFlagStaleAfter))
		fs.String("lang", "", loc.T(locale.KeyCLIFlagLang))
		fs.Bool("version", false, loc.T(locale.KeyCLIFlagVersion))

		var buf bytes.Buffer
		writeUsage(&buf, loc, fs)
		out := buf.String()
		for _, want := range tc.contains {
			if !strings.Contains(out, want) {
				t.Errorf("lang=%s usage missing %q:\n%s", tc.lang, want, out)
			}
		}
	}
}
