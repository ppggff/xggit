package gitread

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrGitUnavailable = errors.New("Git unavailable or required read-only options unsupported")
var ErrGitNoLazyFetch = errors.New("Git must support --no-lazy-fetch (upstream Git 2.45 or later)")

type Capabilities struct {
	localProbePath    string // runtime-only evidence from the actual --version process
	GitVersion        string
	ObjectFormat      string
	PartialClone      bool
	PartialCloneKnown bool
}

// Probe the actual executable rather than inferring flag support from its version.
// Keep the same sanitized environment; this command neither opens a repo nor fetches.
func probeGit(parent context.Context, path string) (info Capabilities, err error) {
	budget := 5 * time.Second
	if ExecutorFromContext(parent).SSH.Host != "" {
		budget = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	result := runQuery(ctx, gitQuery{Dir: path, Operation: "capability-probe", Probe: true, Limit: 4096, ErrorLimit: 4096, Timeout: budget})
	if result.Err != nil {
		if strings.Contains(string(result.Stderr), "unknown option: --no-lazy-fetch") {
			return info, fmt.Errorf("%w: %w: %w", ErrGitUnavailable, ErrGitNoLazyFetch, result.Err)
		}
		return info, fmt.Errorf("%w: %w", ErrGitUnavailable, result.Err)
	}
	info.GitVersion = strings.TrimSpace(string(result.Output))
	info.localProbePath = result.localProbePath
	return info, nil
}

func partialCloneConfig(data string) (partial, known bool) {
	values := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		if line == "" {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		values[key] = strings.ToLower(strings.TrimSpace(value))
	}
	known = true
	for key, value := range values {
		if key == "extensions.partialclone" {
			partial = partial || value != ""
			continue
		}
		switch value {
		case "true", "yes", "on", "1", "":
			partial = true
		case "false", "no", "off", "0":
		default:
			known = false
		}
	}
	return
}
