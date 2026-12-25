// Package searchterm is the language of search conditions: their kinds, the
// expression a person writes, the edits of a list of them and what they mark in
// the text that is shown.
package searchterm

// Kind is the stored name of a kind that commands name by ID.
func Kind(id string) string {
	return map[string]string{"commit": "提交", "message": "提交信息", "author": "作者", "committer": "提交者", "pickaxe": "代码变更", "ref": "提交 ID / 引用", "code": "版本代码", "hash": "提交 ID", "branch": "分支或标签", "path": "文件路径", "date": "日期范围"}[id]
}

// Identity is the text that finds a person: the address if it is known, and
// otherwise the name.
func Identity(name, email string) string {
	if email != "" {
		return "<" + email + ">"
	}
	return name
}

// KindID is the ID of a stored kind, or that of the default.
func KindID(kind string) string {
	for _, id := range []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code", "hash", "branch", "path", "date"} {
		if Kind(id) == kind {
			return id
		}
	}
	return "commit"
}

// Alias is how an expression spells a kind.
func Alias(kind string) string {
	switch kind {
	case "提交":
		return "all"
	case "代码变更":
		return "change"
	case "分支或标签":
		return "ref"
	}
	return KindID(kind)
}
