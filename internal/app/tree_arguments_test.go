package app

import "testing"

func TestTreeExpansionRejectsMalformedEntriesBeforeLookingUpPage(t *testing.T) {
	a := sidebarFixture(t)
	for _, tc := range []struct{ raw, reason string }{
		{`{"tree":"files","page":"gone","treeChanges":[{"target":"folder","expanded":"yes"}]}`, "命令参数类型无效"},
		{`{"tree":"files","page":"gone","treeChanges":[{"target":"folder","extra":false}]}`, "命令参数类型无效"},
		{`{"tree":"sidebar","page":"gone","treeChanges":[{"target":1}]}`, "命令参数类型无效"},
		{`{"tree":"sidebar","treeChanges":[{"target":1}]}`, "缺少参数：page"},
	} {
		result := a.ExecuteUICommand(commandRequest("tree.expand", tc.raw))
		if result.Status != "rejected" || result.Error == nil || result.Error.Code != "invalid_arguments" || result.Error.Message != tc.reason || len(result.Receipts) != 0 {
			t.Fatal(tc.raw, result.Status, result.Error)
		}
	}
}
