package history

import (
	"encoding/json"
	"fmt"
)

// CheckReversibleSearch limits grouped undo to filters with a defined inverse.
func CheckReversibleSearch(values map[string]json.RawMessage) error {
	var kind string
	_ = json.Unmarshal(values["kind"], &kind)
	if kind != "message" && kind != "author" && kind != "committer" && kind != "pickaxe" {
		return fmt.Errorf("可逆搜索必须明确指定筛选类型")
	}
	return nil
}
