package uitext

import (
	"testing"
)

func TestHistoryLocaleUsesOnlyFirstLanguage(t *testing.T) {
	c := Catalog{"作者：": "By ", "未记录": "Missing"}
	zh, en := c.History(), c.History("en", "zh-Hans")
	if !en.English || zh.English || zh.Author != "作者：" || en.Author != "By " || en.Missing != "Missing" || en.OrderHint != zh.OrderHint {
		t.Fatal(zh, en)
	}
	if c.Text([]string{"zh-Hans", "en"})("未记录") != "未记录" {
		t.Fatal("ignored explicit language")
	}
}
