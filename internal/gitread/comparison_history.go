package gitread

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const ComparisonHistoryLimit = 160

type ComparisonHistoryRow struct {
	Commit Commit
	Side   string
}

type ComparisonHistory struct {
	Rows               []ComparisonHistoryRow
	OldCount, NewCount int
	Shallow            bool
}

// ReadComparisonHistory walks the symmetric difference of two fixed commits.
// Boundary rows are the shared parents immediately below the displayed range.
func (r *Repo) ReadComparisonHistory(ctx context.Context, old, next string, paths []string) (ComparisonHistory, error) {
	var history ComparisonHistory
	if !validOID(old) || !validOID(next) || old == r.EmptyTree || next == r.EmptyTree {
		return history, fmt.Errorf("历史差距需要两个有效提交")
	}
	ctx = r.Context(ctx)
	args := []string{"--literal-pathspecs", "rev-list", "--left-right"}
	if len(paths) > 0 {
		args = append(args, "--full-history")
	}
	end := append([]string{old + "..." + next, "--"}, paths...)
	countArgs := append([]string{"--literal-pathspecs", "rev-list", "--count"}, args[2:]...)
	raw, err := run(ctx, r.Path, 128, append(countArgs, end...)...)
	if err != nil {
		return history, err
	}
	counts := strings.Fields(string(raw))
	if len(counts) != 2 {
		return history, fmt.Errorf("无法解析两侧提交数量")
	}
	history.OldCount, err = strconv.Atoi(counts[0])
	if err != nil {
		return history, err
	}
	history.NewCount, err = strconv.Atoi(counts[1])
	if err != nil {
		return history, err
	}
	history.Shallow = len(r.shallowIDs) > 0
	if len(paths) == 0 && history.OldCount+history.NewCount <= ComparisonHistoryLimit {
		args = append(args, "--boundary")
	}
	args = append(args, "--topo-order", "--max-count="+strconv.Itoa(ComparisonHistoryLimit))
	raw, err = run(ctx, r.Path, MaxOutput, append(args, end...)...)
	if err != nil {
		return history, err
	}
	var ids, shared []string
	var sides []string
	for _, line := range strings.Fields(string(raw)) {
		side := ""
		switch line[0] {
		case '<':
			side = "old"
		case '>':
			side = "new"
		case '-':
			if len(shared) < ComparisonHistoryLimit {
				shared = append(shared, line[1:])
			}
			continue
		default:
			return history, fmt.Errorf("无法解析比较历史")
		}
		ids = append(ids, line[1:])
		sides = append(sides, side)
	}
	if len(shared) > 0 {
		args := append([]string{"rev-list", "--topo-order", "--max-count=" + strconv.Itoa(ComparisonHistoryLimit)}, shared...)
		raw, err := run(ctx, r.Path, MaxOutput, append(args, "--")...)
		if err != nil {
			return history, err
		}
		for _, id := range strings.Fields(string(raw)) {
			ids = append(ids, id)
			sides = append(sides, "common")
		}
	}
	commits, err := r.CommitObjects(ctx, ids)
	if err != nil {
		return history, err
	}
	for i, commit := range commits {
		history.Rows = append(history.Rows, ComparisonHistoryRow{Commit: commit, Side: sides[i]})
	}
	return history, nil
}
