package feature

import (
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
)

func TestPublicationDelegationNeverWidenedByASibling(t *testing.T) {
	base := Publishes("item.changed")
	owned := base.And(PageRead(), PageRead()).After("window", "item.chosen").After("window", "item.chosen").Closes("commands")
	model := cmdkernel.ResultContract{Tasks: "activity", Notification: "events"}
	result := owned.Result("show", model)
	if err := ValidateResult(StateWorkspace, ResultReading, result, false); err != nil {
		t.Fatal(err)
	}
	if !result.AllowsTask(cmdkernel.DiscardCanceledRead) || result.AllowsTask(cmdkernel.SettleCanceledTransaction) || result.AllowsTask(0) || len(result.Related()) != 2 || !result.Allows("show", "window", "item.chosen", true) || result.Allows("show", "window", "item.chosen", false) {
		t.Fatal(result)
	}
	for _, name := range []string{"page.closed", "page.renamed", "file.changed", "panel.closed", "item.chosen"} {
		if result.Allows("show", "", name, true) {
			t.Fatal("borrowed unrelated effect", name)
		}
	}
	result.TaskPolicies[0] = "changed"
	result.Effects[0] = "changed"
	if again := owned.Result("show", model); again.TaskPolicies[0] != "read" || again.Effects[0] != "item.changed" {
		t.Fatal("writable plan escaped")
	}
	if plain := base.Result("plain", model); len(plain.TaskPolicies) != 0 || len(plain.Related()) != 0 || !slices.Equal(plain.Effects, []string{"item.changed"}) {
		t.Fatal("sibling widened")
	}
	for _, invalid := range []EffectPlan{Publishes("first", "first"), base.After("", "unknown"), base.After("x", "item.*"), base.After("any.*", "item.saved"), base.After("window", "panel.closed").Closes("window"), EffectPlan{}.After("window", "panel.closed")} {
		if ValidateResult(StateWorkspace, ResultReading, invalid.Result("show", model), false) == nil {
			t.Fatal("invalid declaration admitted", invalid)
		}
	}
	if ValidateResult(StateObservation, ResultObservation, EffectPlan{}.Closes("other").Result("read", model), true) == nil {
		t.Fatal("query owns a dismissal")
	}
}
