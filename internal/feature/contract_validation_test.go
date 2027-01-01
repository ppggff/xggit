package feature

import (
	"reflect"
	"testing"
	"xggit/internal/cmdkernel"
)

func TestCommandContractsValidateFieldsAndOwners(t *testing.T) {
	type row struct {
		ID string `json:"id,omitempty"`
	}
	type snapshot struct {
		Rows map[string][]*[1]row `json:"rows"`
	}
	model := reflect.TypeFor[snapshot]()
	state := StateContract{Owners: []string{"application-settings", "workspace", "repository", "page", "file", "current-run"}, Fields: []string{"rows.id"}, Default: "empty", Save: "no", SaveFailure: "keep", Restore: "install"}
	if err := ValidateState(state, model); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"missing", "rows.missing", "rows.id.id"} {
		bad := state
		bad.Fields = []string{invalid}
		if ValidateState(bad, model) == nil {
			t.Fatal(invalid)
		}
	}
	state.Owners = []string{"unknown"}
	if ValidateState(state, model) == nil || ValidateState(StateContract{}, model) == nil {
		t.Fatal("accepted unsupported owner or missing declaration")
	}
}
func TestStateContractFollowsFlatValueGroupsOnly(t *testing.T) {
	type fields struct {
		Title string `json:"title"`
	}
	type flat struct{ fields }
	type nested struct {
		fields `json:"group"`
	}
	type recursive struct{ *recursive }
	if !StateFieldExists(reflect.TypeFor[flat](), []string{"title"}) ||
		!StateFieldExists(reflect.TypeFor[nested](), []string{"group", "title"}) ||
		StateFieldExists(reflect.TypeFor[nested](), []string{"title"}) ||
		StateFieldExists(reflect.TypeFor[recursive](), []string{"unknown"}) {
		t.Fatal("state fields must follow the published names")
	}
}

func TestResultContractsUseTheRegisteredRoute(t *testing.T) {
	query := cmdkernel.ResultContract{Effects: []string{}, TaskPolicies: []string{}, Tasks: "none", Notification: "no"}
	action := cmdkernel.ResultContract{Effects: []string{"layout.saved", "panel.opened"}, TaskPolicies: []string{"read", "transaction"}, Tasks: "read", Notification: "yes"}
	if ValidateResult(StateObservation, ResultObservation, query, true) != nil || ValidateResult(StateWorkspace, ResultAuxiliary, action, false) != nil {
		t.Fatal("rejected registered route")
	}
	if ValidateResult(StateWorkspace, ResultObservation, query, true) == nil || ValidateResult(StateObservation, ResultObservation, action, false) == nil || ValidateResult(StateObservation, ResultObservation, action, true) == nil || ValidateResult(StateWorkspace, ResultAuxiliary, query, false) == nil {
		t.Fatal("accepted query/action mismatch")
	}
	barrier := action
	barrier.TaskPolicies = []string{"sequence-barrier"}
	if ValidateResult(StateWorkspace, ResultSequence, barrier, false) != nil {
		t.Fatal("separate barrier rejected")
	}
	for _, policies := range [][]string{{"sequence-barrier", "read"}, {"transaction", "transaction"}} {
		barrier.TaskPolicies = policies
		if ValidateResult(StateWorkspace, ResultSequence, barrier, false) == nil {
			t.Fatal("ambiguous task policy", policies)
		}
	}
	invalid := action
	invalid.Effects = []string{"panel.*"}
	if ValidateResult(StateWorkspace, ResultAuxiliary, invalid, false) == nil {
		t.Fatal("wildcard restored")
	}
	invalid.Effects = []string{"panel..*"}
	if ValidateResult(StateWorkspace, ResultAuxiliary, invalid, false) == nil {
		t.Fatal(invalid)
	}
	invalid = action
	invalid.TaskPolicies = []string{"write"}
	if ValidateResult(StateWorkspace, ResultAuxiliary, invalid, false) == nil {
		t.Fatal(invalid)
	}
	if HandlerFor("command") != "feature:command" {
		t.Fatal("handler identity")
	}
	for _, v := range []struct {
		id                     string
		result                 ResultID
		prepare, answer, valid bool
	}{
		{"", ResultAuxiliary, true, false, false}, {"id", "", true, false, false}, {"id", ResultAuxiliary, false, false, false}, {"id", ResultAuxiliary, true, true, false}, {"id", ResultAuxiliary, true, false, true}, {"id", ResultObservation, false, true, true},
	} {
		if got := DescribeRoute(v.id, v.result, v.prepare, v.answer); got.Valid != v.valid || got.Query != v.answer {
			t.Fatal(v, got)
		}
	}
}
