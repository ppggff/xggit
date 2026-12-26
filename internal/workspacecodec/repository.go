package workspacecodec

import (
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/searchread"
	"xggit/internal/workspacesnapshot"
)

func EncodeCommit(v gitread.Commit) workspacesnapshot.GitreadCommit {
	var out workspacesnapshot.GitreadCommit
	id := v.Identity()
	out.SummaryOnly = v.SummaryOnly
	out.Shallow = v.Shallow
	out.OID = v.OID
	out.Parents = slices.Clone(v.Parents)
	out.Author = v.Author
	out.Email = id.Email
	out.Committer = id.Committer
	out.CommitterEmail = id.CommitterEmail
	out.Message = v.Message
	out.Time = v.Time
	out.CommitTime = id.CommitTime
	return out
}

func DecodeCommit(v workspacesnapshot.GitreadCommit) gitread.Commit {
	var out gitread.Commit
	var id gitread.CommitIdentity
	out.SummaryOnly = v.SummaryOnly
	out.Shallow = v.Shallow
	out.OID = v.OID
	out.Parents = slices.Clone(v.Parents)
	out.Author = v.Author
	id.Email = v.Email
	id.Committer = v.Committer
	id.CommitterEmail = v.CommitterEmail
	out.Message = v.Message
	out.Time = v.Time
	id.CommitTime = v.CommitTime
	return out.WithIdentity(id)
}

func EncodeBookmark(v bookmark.Bookmark) workspacesnapshot.AppBookmark {
	var out workspacesnapshot.AppBookmark
	out.Kind = v.Kind
	out.Target = v.Target
	out.Label = v.Label
	out.Path = v.Path
	return out
}

func DecodeBookmark(v workspacesnapshot.AppBookmark) bookmark.Bookmark {
	var out bookmark.Bookmark
	out.Kind = v.Kind
	out.Target = v.Target
	out.Label = v.Label
	out.Path = v.Path
	return out
}

func EncodeSearchTarget(v searchread.Target) workspacesnapshot.SearchreadTarget {
	var out workspacesnapshot.SearchreadTarget
	out.Path = v.Path
	out.Line = v.Line
	return out
}

func DecodeSearchTarget(v workspacesnapshot.SearchreadTarget) searchread.Target {
	var out searchread.Target
	out.Path = v.Path
	out.Line = v.Line
	return out
}

func EncodeQuery(v gitread.Query) workspacesnapshot.GitreadQuery {
	var out workspacesnapshot.GitreadQuery
	out.Filters = Slice(v.Filters, EncodeHistoryFilter)
	out.Order = v.Order
	out.Tips = slices.Clone(v.Tips)
	out.Exact = slices.Clone(v.Exact)
	out.Skip = v.Skip
	out.Limit = v.Limit
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.Follow = v.Follow
	out.Regexp = v.Regexp
	return out
}

func DecodeQuery(v workspacesnapshot.GitreadQuery) gitread.Query {
	var out gitread.Query
	out.Filters = Slice(v.Filters, DecodeHistoryFilter)
	out.Order = v.Order
	out.Tips = slices.Clone(v.Tips)
	out.Exact = slices.Clone(v.Exact)
	out.Skip = v.Skip
	out.Limit = v.Limit
	out.Text = v.Text
	out.Kind = v.Kind
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	out.Follow = v.Follow
	out.Regexp = v.Regexp
	return out
}

func EncodeComparison(v gitread.Comparison) workspacesnapshot.GitreadComparison {
	var out workspacesnapshot.GitreadComparison
	out.Old = v.Old
	out.New = v.New
	out.Scope = v.Scope
	out.IgnoreSpace = v.IgnoreSpace
	return out
}

func DecodeComparison(v workspacesnapshot.GitreadComparison) gitread.Comparison {
	var out gitread.Comparison
	out.Old = v.Old
	out.New = v.New
	out.Scope = v.Scope
	out.IgnoreSpace = v.IgnoreSpace
	return out
}

func EncodeHistoryFilter(v gitread.HistoryFilter) workspacesnapshot.GitreadHistoryFilter {
	var out workspacesnapshot.GitreadHistoryFilter
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	return out
}

func DecodeHistoryFilter(v workspacesnapshot.GitreadHistoryFilter) gitread.HistoryFilter {
	var out gitread.HistoryFilter
	out.Path = v.Path
	out.Since = v.Since
	out.Until = v.Until
	return out
}
