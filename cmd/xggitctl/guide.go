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
func runGuide(args []string, help bool, out, diag io.Writer) int {
	fail := func(err error) int { return reportError(diag, slices.Contains(args, "--json"), err, nil) }
	var rest []string
	lang := ""
	for i := 0; i < len(args); i++ {
		if args[i] != "--lang" {
			rest = append(rest, args[i])
			continue
		}
		i++
		if lang != "" || i >= len(args) || (args[i] != "en" && args[i] != "zh") {
			return fail(usageError("expected --lang en or --lang zh"))
		}
		lang = args[i]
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
	o, err := parseArgs(rest)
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
