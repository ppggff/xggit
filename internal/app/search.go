package app

func historySearchInputs(p *page) (string, string) {
	if p.queryKind == "提交 ID / 引用" || p.queryKind == "版本代码" {
		return p.query.Text, p.query.Kind
	}
	return p.queryText, p.queryKind
}

func historySearchRegexp(p *page) bool {
	if p.queryKind == "提交 ID / 引用" || p.queryKind == "版本代码" {
		return p.query.Regexp
	}
	return p.searchRegexp
}
