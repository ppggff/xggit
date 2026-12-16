package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode"

	"xggit/internal/agentguide"
)

func TestGuideAndHelpLanguage(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	invoke := func(want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		if code := runCLI(context.Background(), args, nil, &out, &diag); code != want {
			t.Fatalf("%v exit=%d %s", args, code, diag.String())
		}
		return out.String()
	}
	t.Setenv("LANG", "zh_CN.UTF-8")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LC_ALL", "")
	if invoke(0, "guide") != agentguide.Guide("zh") {
		t.Fatal("LANG ignored")
	}
	t.Setenv("LC_MESSAGES", "en_GB.UTF-8")
	if invoke(0, "guide") != agentguide.Guide("en") {
		t.Fatal("LC_MESSAGES ignored")
	}
	t.Setenv("LC_ALL", "zh-Hans")
	if invoke(0, "guide") != agentguide.Guide("zh") {
		t.Fatal("LC_ALL ignored")
	}
	for _, lang := range []string{"zh", "en"} {
		for _, args := range [][]string{{"guide", "--lang", lang}, {"--lang", lang, "--help"}, {"--help", "--lang", lang}} {
			body := invoke(0, args...)
			for _, fragment := range []string{"history list", "--expr", "ui state --include search", "ui find set", "ui filter set", "--join", "--wait", "ui background", "file list --all", "cursor_expired", "tag list", "targetType"} {
				if !strings.Contains(body, fragment) {
					t.Fatalf("%v missing %q", args, fragment)
				}
			}
			if strings.Contains(strings.ToLower(body), "skill") || !strings.Contains(body, "history latest") || strings.ContainsFunc(body, func(r rune) bool { return unicode.Is(unicode.Han, r) }) != (lang == "zh") {
				t.Fatal(lang, body)
			}
		}
		var v struct {
			SchemaVersion int
			Guide         string
		}
		if err := json.Unmarshal([]byte(invoke(0, "--state-dir", t.TempDir(), "--instance", "aaaa0000-0000-4000-8000-000000000001", "--lang", lang, "guide", "--json")), &v); err != nil || v.SchemaVersion != 1 || v.Guide != agentguide.Guide(lang) {
			t.Fatal(err, v)
		}
	}
	invoke(2, "guide", "--lang", "fr")
	invoke(2, "guide", "--lang", "zh", "--lang", "en")
	invoke(2, "guide", "--lang")
	invoke(2, "guide", "extra")
	invoke(2, "skill", "show")
	invoke(2, "skill", "install", "example")
}
