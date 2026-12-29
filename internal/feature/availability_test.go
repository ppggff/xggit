package feature

import (
	"testing"
)

func TestAvailabilityUsesDeclaredOrderAndStopsAtFirstAnswer(t *testing.T) {
	var log string
	check := func(name string) Check[int, string] {
		return func(n int, d string) (bool, string) {
			if n != 2 {
				t.Fatal("lost context")
			}
			log += name
			if d == name {
				return false, "blocked"
			}
			return false, ""
		}
	}
	p := Prerequisites[int, string]{Closing: check("c"), Owner: check("o"), Window: check("w")}
	tr := func(s string) string { return "!" + s }
	for _, tc := range []struct {
		windowless, first, offline bool
		stop, order, reason        string
		allow                      bool
	}{
		{false, false, true, "", "corw", "", true}, {false, false, false, "o", "co", "!blocked", false},
		{false, true, true, "", "crow", "", false}, {false, true, true, "r", "cr", "!blocked", false},
		{true, true, true, "w", "cor", "", false}, {true, false, true, "r", "cor", "!blocked", false},
	} {
		log = ""
		profile := p.ForRule(check("r"), tc.windowless, tc.first, tc.offline)
		if profile.Validate() != nil || profile.AllowsOffline() != tc.allow || profile.Reason(2, tc.stop, tr) != tc.reason || log != tc.order {
			t.Fatal(tc, log)
		}
	}
	stop := func(int, string) (bool, string) { return true, "" }
	conditions := []Check[int, string]{stop, check("w")}
	end := Checks(conditions...)
	conditions[0] = nil
	if end.Reason(2, "w", tr) != "!" {
		t.Fatal("terminal answer or installed list changed")
	}
	for _, missing := range []Availability[int, string]{{}, Checks[int, string](nil)} {
		if missing.Validate() == nil || missing.Reason(2, "", tr) != "命令缺少可用合同" {
			t.Fatal("missing rule")
		}
	}
	if (OwnerStatus{}).Reason(true, true, false) != "请先打开仓库" || (OwnerStatus{Repository: true, Offline: true}).Reason(true, true, false) != "仓库暂不可用，请重试" || (OwnerStatus{Repository: true, Offline: true}).Reason(true, true, true) != "没有活动页面" || (OwnerStatus{Page: true}).Reason(false, true, false) != "" {
		t.Fatal("owner checks changed order")
	}
}
func TestRowRulesBindEachCommandOnce(t *testing.T) {
	rows := RowRules[string, int]{}
	check := func(s string, i int) string { return s }
	rows.AddRule("a", check)
	rows.Require("a", AvailablePresentation, false, nil)
	rows.Require("b", AvailableResult, true, check)
	rows.Require("c", AvailableBase, false, nil)
	if rows["a"]("r", 1) != "r" || rows["b"]("s", 1) != "s" || rows["c"] != nil {
		t.Fatal("lost row registration")
	}
	for _, attempt := range []func(){
		func() { rows.AddRule("a", check) },
		func() { rows.Require("a", AvailableResult, true, check) },
		func() { rows.Require("c", AvailablePresentation, true, check) },
		func() { rows.Require("c", AvailableResult, false, nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("conflict or missing check accepted")
				}
			}()
			attempt()
		}()
	}
}
