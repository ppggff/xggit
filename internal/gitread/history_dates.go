package gitread

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

func (r *Repo) needsHistoryDateFallback(ctx context.Context, q Query) bool {
	if q.Follow && q.Path != "" && (q.Since != "" || q.Until != "") {
		// Applying either bound in Git can skip a rename that is needed
		// to find later matches under the former name.
		return true
	}
	if q.Since == "" {
		return false
	}
	// Read the discovery result only for the same executable and endpoint.
	// A newly configured local executor can supply its own verified version.
	executor := ExecutorFromContext(ctx)
	version := ""
	if r.binding != nil && r.binding.executor == executor {
		version = r.Capabilities.GitVersion
	} else if executor.SSH.Host == "" {
		version = executor.Version
	}
	value, ok := strings.CutPrefix(version, "git version ")
	majorText, rest, hasMinor := strings.Cut(value, ".")
	minorText, _, _ := strings.Cut(rest, ".")
	major, majorErr := strconv.Atoi(majorText)
	minor, minorErr := strconv.Atoi(minorText)
	// Unrecognized versions can always use the compatible traversal.
	return !ok || !hasMinor || majorErr != nil || minorErr != nil || major < 2 || major == 2 && minor < 37
}

func (r *Repo) historyDateBound(ctx context.Context, option, input, prefix string, unbounded int64) (int64, error) {
	if input == "" {
		return unbounded, nil
	}
	// Ask the bound Git to normalize the date (including approximate dates
	// and its timezone). rev-parse does not traverse or prune the history.
	value, err := run(ctx, r.Path, 4096, "rev-parse", option+input)
	if err != nil {
		return 0, err
	}
	stamp, ok := strings.CutPrefix(strings.TrimSpace(string(value)), prefix)
	bound, err := strconv.ParseInt(stamp, 10, 64)
	if !ok || err != nil {
		return 0, fmt.Errorf("历史日期范围格式错误")
	}
	return bound, nil
}

func (r *Repo) datedHistoryIDs(ctx context.Context, q Query) ([]string, error) {
	since, err := r.historyDateBound(ctx, "--since=", q.Since, "--max-age=", math.MinInt64)
	if err != nil {
		return nil, err
	}
	until, err := r.historyDateBound(ctx, "--until=", q.Until, "--min-age=", math.MaxInt64)
	if err != nil {
		return nil, err
	}
	q.Since, q.Until = "", ""
	args, err := historyArgs(q, "%H%x09%ct", false)
	if err != nil {
		return nil, err
	}
	var ids []string
	err = streamHistoryCommand(ctx, r.Path, args, nil, func(out io.Reader) error {
		scanner := bufio.NewScanner(out)
		scanner.Split(splitHistoryField)
		scanner.Buffer(make([]byte, 256), 256)
		for scanner.Scan() {
			if err := ctx.Err(); err != nil {
				return err
			}
			id, date, ok := bytes.Cut(scanner.Bytes(), []byte{'\t'})
			committed, err := strconv.ParseInt(string(date), 10, 64)
			if !ok || !validOID(id) || err != nil {
				return fmt.Errorf("历史日期记录格式错误")
			}
			if committed >= since && committed <= until {
				ids = append(ids, string(id))
			}
		}
		return scanner.Err()
	})
	if err != nil {
		return nil, err
	}
	return ids, ctx.Err()
}
