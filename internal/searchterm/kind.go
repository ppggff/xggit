// Package searchterm is the language of search conditions: their kinds, the
// expression a person writes, the edits of a list of them and what they mark in
// the text that is shown.
package searchterm

// Kind is the stored name of a kind that commands name by ID.
func Kind(id string) string {
	switch id {
	case "commit":
		return "提交"
	case "message":
		return "提交信息"
	case "author":
		return "作者"
	case "committer":
		return "提交者"
	case "pickaxe":
		return "代码变更"
	case "ref":
		return "提交 ID / 引用"
	case "code":
		return "版本代码"
	case "hash":
		return "提交 ID"
	case "branch":
		return "分支或标签"
	case "path":
		return "文件路径"
	case "date":
		return "日期范围"
	}
	return ""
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
