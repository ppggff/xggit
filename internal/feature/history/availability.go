package history

import "xggit/internal/feature"

const (
	availableFold  feature.AvailabilityID = "history-fold"
	availableLoad  feature.AvailabilityID = "history-load"
	availableInput feature.AvailabilityID = "history-input"
	availableScope feature.AvailabilityID = "history-scope"
	ReadingReason                         = "历史列表正在读取"
)

// Conditions is the small read model shared by menu questions and admission.
// Computing it never copies the applied query, selection or result window.
type Conditions struct {
	History, Table, File, Search                bool
	Dynamic, Restoring, Busy, Reading, Editable bool
	More, Visible, Searched                     bool
	Start                                       int
}

func (c Conditions) Disabled(id, mode string) string {
	switch id {
	case "history.scope":
		if !c.Dynamic {
			return "当前页面不支持历史筛选"
		}
		if c.Restoring {
			return "请等待本页历史恢复完成"
		}
	case "history.search", "history.filter.add", "history.filters.clear":
		if c.History && !c.Editable {
			return ReadingReason
		}
		if !c.History && !(id == "history.search" && c.Search) {
			return "当前页面不支持历史筛选"
		}
	case "history.load":
		if !c.History || c.Restoring {
			return "当前页面不支持加载历史"
		}
		if c.Busy {
			return "请等待历史读取完成"
		}
		if !c.More && (mode != "all" || c.Start == 0) {
			return "当前范围已全部加载"
		}
	case "history.fold":
		if !c.History || c.Restoring {
			return "当前页面不支持折叠历史图"
		}
	case "history.background", "history.find":
		if !c.Table {
			return "当前页面没有历史列表"
		}
		if id == "history.background" && c.Reading || id == "history.find" && !c.Editable {
			return ReadingReason
		}
	case "file.history.configure":
		if !c.File {
			return "请先打开文件历史"
		}
	case "search.navigate", "search.open":
		if c.Restoring || c.Busy {
			return "请等待读取完成"
		}
		if !c.History || !c.Visible {
			return "当前页面没有搜索结果"
		}
		if id == "search.navigate" && !c.Searched {
			return "请先执行历史搜索"
		}
	}
	return ""
}

func rules() []feature.Rule[Host] {
	ask := func(h Host, q feature.Question) string {
		mode := "all"
		if q.Command == "history.load" && len(q.Arguments) != 0 {
			if v, err := feature.Decode[LoadRequest](q.Arguments); err == nil && v.Mode != "" {
				mode = v.Mode
			}
		}
		return h.Conditions().Disabled(q.Command, mode)
	}
	return []feature.Rule[Host]{
		{ID: feature.AvailablePresentation, Unavailable: ask},
		{ID: availableInput, Unavailable: ask}, {ID: availableScope, Unavailable: ask},
		{ID: availableFold, Unavailable: ask, Windowless: true}, {ID: availableLoad, Unavailable: ask, Windowless: true},
	}
}

// A streamed list can already show rows before the primary job finishes.
// A restored index permits reading but does not settle panel navigation.
type Availability struct {
	Rows                          int
	Published, Indexed, Completed bool
}

func (v Availability) Ready() bool   { return v.Published || v.Rows > 0 || v.Indexed }
func (v Availability) Settled() bool { return v.Rows > 0 || v.Completed }
