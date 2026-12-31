package history

import (
	"fmt"
)

// CheckReversibleSearch limits grouped undo to filters with a defined inverse.
func CheckReversibleSearch(kind string) error {
	if kind != "message" && kind != "author" && kind != "committer" && kind != "pickaxe" {
		return fmt.Errorf("可逆搜索必须明确指定筛选类型")
	}
	return nil
}
