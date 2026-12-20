package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/agentguide"
	"xggit/internal/automation"
)

func cliLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if tag := os.Getenv(key); tag != "" {
			base, _, _ := strings.Cut(strings.ToLower(tag), ".")
			if base == "zh" || strings.HasPrefix(base, "zh_") || strings.HasPrefix(base, "zh-") {
				return "zh"
			}
			return "en"
		}
	}
	return "en"
}

// Help and guide are available before discovery, including after a failed SSH login.
func runGuide(invocation cliInvocation, help bool, out, diag io.Writer) int {
	fail := func(err error) int { return reportError(diag, invocation.has("--json"), err, nil) }
	if invocation.err != nil {
		return fail(usageError(invocation.err.Error()))
	}
	options := invocation.options
	invocation.options = nil
	lang := ""
	for _, option := range options {
		if option.name != "--lang" {
			invocation.options = append(invocation.options, option)
			continue
		}
		if lang != "" || option.value != "en" && option.value != "zh" {
			return fail(usageError("expected --lang en or --lang zh"))
		}
		lang = option.value
	}
	if lang == "" {
		lang = cliLanguage()
	}
	if help {
		if _, err := fmt.Fprint(out, objectHelp(lang)); err != nil {
			return fail(err)
		}
		return 0
	}
	o, err := parseArgs(invocation)
	if err != nil {
		return fail(usageError(err.Error()))
	}
	if !slices.Equal(o.words, []string{"guide"}) || o.verbose || o.instance != "" && !automation.ValidInstance(o.instance) {
		return fail(usageError("xggitctl guide [--lang zh|en] [--json]"))
	}
	if o.directory != "" {
		directory, e := filepath.Abs(o.directory)
		if e != nil {
			return fail(e)
		}
		if e = checkFixedDirectory(directory); e != nil {
			return fail(e)
		}
	}
	guide := agentguide.Guide(lang)
	if o.json {
		err = json.NewEncoder(out).Encode(map[string]any{"schemaVersion": 1, "guide": guide})
	} else {
		_, err = fmt.Fprint(out, guide)
	}
	if err != nil {
		return fail(err)
	}
	return 0
}
