package app

import "testing"

func TestDiscussionQueriesKeepOriginalArgumentErrors(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := commandObservationFixture()
	for _, id := range []string{"todo.list", "todo.get", "thread.list", "thread.get"} {
		for _, raw := range []string{`{"limit":-1}`, `{"limit":0.5}`, `{"expectedRevision":-1}`} {
			r := a.ExecuteUICommand(commandRequest(id, raw))
			if r.Status != "rejected" || r.Error == nil || r.Error.Code != "invalid_arguments" || r.Error.Message != "无效查询参数" {
				t.Errorf("%s rejected %s with %+v", id, raw, r.Error)
			}
		}
	}
}

func TestCommandWireCannotSupplyResolvedEvidence(t *testing.T) {
	a := commandObservationFixture()
	for _, key := range []string{`"source":{"path":"forged"}`, `"sourceMarkNumber":123`, `"excerpt":"fake"`, `"addedBy":{"clientId":"robot"}`, `"proposedBy":{}`} {
		raw := `{"repository":"repo","title":"title","requestId":"id","todoType":"composite","itemChanges":[{"action":"add","item":{"kind":"git",` + key + `}}]}`
		r := a.ExecuteUICommand(commandRequest("todo.create", raw))
		if r.Status != "rejected" || r.Error == nil || r.Error.Code != "invalid_arguments" || r.ActionID != "" {
			t.Fatalf("%s: %+v", key, r)
		}
	}
}
