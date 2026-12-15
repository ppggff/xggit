// Package agentguide contains offline instructions and the desktop handoff.
package agentguide

import (
	_ "embed"
	"runtime"
	"strings"
)

//go:embed guide.md
var chinese string

//go:embed guide.en.md
var english string

func Guide(lang string) string {
	if lang == "en" {
		return english
	}
	return chinese
}

func Command(executable, directory, instance string) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	prefix := ""
	if runtime.GOOS == "windows" {
		prefix = "& "
		quote = func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	}
	cmd := prefix + quote(executable)
	if directory != "" {
		cmd += " --state-dir " + quote(directory)
	}
	if instance != "" {
		cmd += " --instance " + quote(instance)
	}
	return cmd
}
