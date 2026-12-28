package discussion

import (
	"testing"
)

func TestDiscussionLabelsAreDetached(t *testing.T) {
	a := Labels(func(v string) string { return "local:" + v })
	b := Labels(func(v string) string { return v })
	for _, key := range []string{"新建 Todo", "讨论草稿", "跳转原位置"} {
		if a[key] != "local:"+key || b[key] != key {
			t.Fatal(key)
		}
		delete(a, key)
		if b[key] != key {
			t.Fatal("renderer shared its labels")
		}
	}
}
