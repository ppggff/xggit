package compare

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// OptionsFor avoids materializing a comparison for a non-reading page.
func OptionsFor(kind pagekind.Kind, load func() Page) *Options {
	if !kind.Traits().Reading {
		return nil
	}
	return load().Options()
}
func Configuration(target readtarget.ReadingTarget, part, parent int, order string) feature.ConfigurationSummary {
	return feature.ConfigurationSummary{Comparison: target.Comparison, Scope: target.Scope, Part: part, Parent: parent + 1, Order: order}
}
func (p Page) FindCommit(oid string, listed func(string) gitread.Commit) gitread.Commit {
	if oid != "" {
		if _, pair, paired := p.Compared(); paired {
			for _, commit := range pair {
				if commit.OID == oid {
					return commit
				}
			}
		}
	}
	return listed(oid)
}

// SourceKey changes with the actual executor or its configuration failure.
func SourceKey(location string, executor gitread.Executor, err error) string {
	return cmdkernel.Key([]any{location, executor, fmt.Sprint(err)})
}
