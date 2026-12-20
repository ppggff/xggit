package main

import (
	"fmt"
	"strings"
)

type cliOption struct {
	name, value string
}

type cliInvocation struct {
	words             []string
	options           []cliOption
	err               error
	invalidConnection bool
}

// Only this parser interprets argv. A query consumes its next word verbatim,
// and all words following an option separator are positional arguments.
func parseInvocation(argv []string) cliInvocation {
	var result cliInvocation
	for i := 0; i < len(argv); i++ {
		name := argv[i]
		if name == "--" {
			result.words = append(result.words, argv[i+1:]...)
			break
		}
		if name != "-h" && !strings.HasPrefix(name, "--") {
			result.words = append(result.words, name)
			continue
		}
		if name == "-h" {
			name = "--help"
		}
		option := cliOption{name: name, value: "true"}
		connectionOption := name == "--state-dir" || name == "--instance"
		switch name {
		case "--all", "--brief", "--context", "--excerpt", "--follow", "--help", "--json",
			"--mentions-me", "--no-wait", "--opened", "--patch", "--selection", "--source",
			"--stat", "--unfiltered", "--verbose", "--visible", "--wait":
		case "--add-item", "--around", "--at", "--at-ref", "--body", "--body-file", "--call",
			"--command", "--commit", "--cursor", "--edit-item", "--expected", "--expr", "--format",
			"--group", "--if-revision", "--if-selection", "--if-view", "--include", "--instance",
			"--intent", "--item", "--join", "--label", "--lang", "--length", "--limit", "--line",
			"--lines", "--mention", "--move-item", "--new", "--note", "--offset", "--old", "--outcome",
			"--page", "--parent", "--path", "--position", "--problem", "--query", "--ref",
			"--remove-item", "--repo", "--request-key", "--rev", "--revision", "--scope", "--side",
			"--since", "--state-dir", "--status", "--title", "--type", "--version", "--worktree":
			if i+1 == len(argv) || name != "--query" && strings.HasPrefix(argv[i+1], "--") {
				result.invalidConnection = result.invalidConnection || connectionOption
				if result.err == nil {
					result.err = fmt.Errorf("missing value for %s", name)
				}
				continue
			}
			i++
			option.value = argv[i]
		default:
			if result.err == nil {
				result.err = fmt.Errorf("unsupported option: %s", name)
			}
			continue
		}
		if connectionOption {
			switch {
			case option.value == "":
				result.invalidConnection = true
				if result.err == nil {
					result.err = fmt.Errorf("missing value for %s", name)
				}
			case result.has(name):
				result.invalidConnection = true
				if result.err == nil {
					result.err = fmt.Errorf("duplicate %s", name)
				}
			}
		}
		result.options = append(result.options, option)
	}
	return result
}

func (v cliInvocation) has(name string) bool {
	for _, option := range v.options {
		if option.name == name {
			return true
		}
	}
	return false
}

func (v cliInvocation) connectionOptions() options {
	var connection options
	for _, option := range v.options {
		switch option.name {
		case "--instance":
			connection.instance = option.value
		case "--state-dir":
			connection.directory = option.value
		}
	}
	return connection
}
