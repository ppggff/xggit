package discussion

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/commandschema"
)

func TestDiscussionOperationInputsAndRemoteAuthority(t *testing.T) {
	// Required inputs for a minimal invocation, separately specified from
	// the public field set. Each kind-dependent rule has its own tests below.
	type spec struct {
		access          permission
		cli, key        bool
		fields, minimal string
	}
	ordinary := spec{changeStatus, false, true, "expectedRevision target", `"target":"t","expectedRevision":1`}
	author := ordinary
	author.access = editOwnContent
	expected := map[string]spec{
		"todo.list":    {readPublished, false, false, "cursor limit status kind title", ""},
		"todo.get":     {readPublished, false, false, "target", `"target":"t"`},
		"thread.list":  {readPublished, false, false, "cursor limit oid", ""},
		"thread.get":   {readPublished, false, false, "target cursor limit", `"target":"t"`},
		"todo.create":  {publishContent, true, true, "title body oid source todoType itemChanges draftId", `"title":"todo"`},
		"todo.update":  {editOwnContent, true, true, "target expectedRevision title body itemChanges markNumber viewToken draftId kind", `"target":"t","title":"next","expectedRevision":1`},
		"todo.status":  {changeStatus, false, true, "target status expectedRevision", `"target":"t","status":"done","expectedRevision":1`},
		"todo.archive": ordinary, "todo.restore": ordinary,
		"todo.create-from-thread": {publishContent, false, true, "target expectedRevision title body draftId", `"target":"t","title":"follow","expectedRevision":1`},
		"thread.create":           {publishContent, true, true, "kind body oid target anchor source expectedRevision draftId", `"kind":"repo","body":"note"`},
		"thread.resolve":          ordinary, "thread.reopen": ordinary,
		"thread.delete":   {localOnly, false, true, ordinary.fields, ordinary.minimal},
		"comment.reply":   {publishContent, true, true, "target parent body expectedRevision draftId", `"target":"t","body":"reply"`},
		"comment.edit":    {editOwnContent, false, true, "target expectedRevision body draftId", `"target":"t","expectedRevision":1,"body":"comment"`},
		"comment.retract": author, "comment.restore": author,
		"collaboration.draft":         {localOnly, false, true, "draftId title body target parent anchor expectedRevision todoType kind oid", `"draftId":"p/todo:new"`},
		"collaboration.draft.discard": {localOnly, false, true, "draftId kind expectedRevision", `"draftId":"p/todo:new"`},
		"collaboration.view":          {localOnly, false, false, "kind target status title body source expectedRevision reading", `"kind":"toggle"`},
		"collaboration.client":        {localOnly, false, false, "kind title target expectedRevision status body source", `"kind":"create","title":"local"`},
		"collaboration.management":    {localOnly, false, false, "kind target", `"kind":"drafts"`},
		"collaboration.grant":         {localOnly, false, false, "title statusWrite", `"title":"agent"`},
		"collaboration.revoke":        {localOnly, false, false, "target", `"target":"t"`},
	}
	if len(requests) != len(expected) || len(expected) != 25 {
		t.Fatal("incomplete operation set")
	}
	h := storeHost(t)
	body := func(in map[string]any) []byte {
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if label, _, extra := RequestAccess("comment.locate"); label != "" || len(extra) != 0 {
		t.Fatal("navigation was classified as store access")
	}
	count := 0
	for _, cmd := range Feature().Commands {
		d := cmd.Definition()
		want, covered := expected[d.ID]
		if !covered {
			continue
		}
		count++
		rule, ok := requests[d.ID]
		if !ok || rule.access != want.access || rule.cli != want.cli || cmd.Query() != (want.access == readPublished) {
			t.Fatal(d.ID, "wrong authorization")
		}
		authority, publication, local := RequestAccess(d.ID)
		if authority == "" || publication != want.cli || len(local) != len(rule.local) {
			t.Fatal(d.ID, "incorrect access projection")
		}
		for i, key := range local {
			if key != rule.local[i].Name {
				t.Fatal(d.ID, key)
			}
			local[i] = ""
			if rule.local[i].Name == "" {
				t.Fatal("escaped authority table")
			}
		}
		policy, params, _, _ := d.TargetParameters()
		if (policy.IntentKey != "") != want.key || !reflect.DeepEqual(rule.fields(), d.Parameters) {
			t.Fatal(d.ID, "wrong source or request-key rule")
		}
		names := strings.Fields(want.fields)
		in := map[string]any{}
		if err := json.Unmarshal([]byte("{"+want.minimal+"}"), &in); err != nil {
			t.Fatal(err)
		}
		names = append(names, "repository")
		if d.ID != "collaboration.management" && d.ID != "collaboration.client" {
			names = append(names, "page")
			in["repository"] = "space"
		}
		if want.key {
			names = append(names, "requestId")
			in["requestId"] = "intent"
		}
		var actual []string
		for _, p := range params {
			actual = append(actual, p.Name)
		}
		slices.Sort(names)
		slices.Sort(actual)
		if !slices.Equal(actual, names) {
			t.Fatal(d.ID, actual, names)
		}
		if _, err := commandschema.SubmittedFields(body(in), params, d.ArgumentLimit); err != nil {
			t.Fatal(d.ID, err)
		}
		for k, v := range in {
			if k == "requestId" {
				continue
			}
			delete(in, k)
			if _, err := commandschema.SubmittedFields(body(in), params, d.ArgumentLimit); err == nil {
				t.Fatal(d.ID, "did not require", k)
			}
			in[k] = v
		}
		bad := "limit"
		if slices.Contains(names, bad) {
			bad = "expectedRevision"
		}
		in[bad] = 1
		if _, err := commandschema.SubmittedFields(body(in), params, d.ArgumentLimit); err == nil {
			t.Fatal(d.ID, "accepted irrelevant field", bad)
		}
		delete(in, bad)
		lookups := 0
		_, _, code := Authorize(h.access.Store, d.ID, body(in), "invalid", func(string, string) (string, bool) { lookups++; return "space", true })
		if want.access == localOnly {
			if code != "command_not_allowed" || lookups != 0 {
				t.Fatal(d.ID, code, lookups)
			}
		} else if code != "collaboration_unauthorized" || lookups != 1 {
			t.Fatal(d.ID, code, lookups)
		}
		for _, private := range rule.local {
			in[private.Name] = nil
			_, _, code = Authorize(h.access.Store, d.ID, body(in), "invalid", nil)
			if code != "invalid_arguments" {
				t.Fatal(d.ID, private.Name, code)
			}
			delete(in, private.Name)
		}
	}
	if count != len(expected) {
		t.Fatal("operation not registered", count)
	}
}

func TestDiscussionSelectorSpecificRequirements(t *testing.T) {
	for _, tc := range []struct {
		id, fields string
		good       bool
	}{
		{"collaboration.client", `"kind":"scope","target":"grant","status":"selected","expectedRevision":4`, true},
		{"collaboration.client", `"kind":"disable","target":"grant","status":"all"`, false},
		{"collaboration.client", `"kind":"create","title":"ok","source":"none"`, false},
		{"collaboration.management", `"kind":"grants"`, false},
		{"collaboration.draft.discard", `"kind":"management","draftId":"draft"`, false},
		{"collaboration.view", `"kind":"scroll","body":"1","status":"2","reading":{"rowKey":"row"}`, true},
		{"collaboration.view", `"kind":"select","target":"t","reading":{"rowKey":"row"}`, false},
		{"collaboration.view", `"kind":"history-confirm"`, false},
		{"collaboration.view", `"kind":"edit","target":"todo:new"`, true},
		{"collaboration.view", `"kind":"find-query","title":""`, true},
		{"collaboration.view", `"kind":"unknown"`, false},
		{"thread.create", `"kind":"line","body":"note"`, false},
		{"thread.create", `"kind":"commit","body":"note"`, false},
		{"thread.create", `"kind":"todo","body":"note"`, false},
		{"thread.create", `"kind":"todo","target":"t","body":"note"`, true},
		{"todo.list", `"title":"ignored"`, false},
		{"todo.status", `"target":"t","expectedRevision":1,"status":"typo"`, false},
		{"todo.create", `"title":"hello","source":"orphan"`, false},
		{"todo.update", `"target":"t","expectedRevision":1,"itemChanges":[{"action":"remove","id":"item"}]`, true},
		{"todo.update", `"target":"t","expectedRevision":1,"markNumber":4,"viewToken":"view"`, true},
		{"todo.update", `"target":"t","expectedRevision":1,"markNumber":4`, false},
		{"todo.update", `"target":"t","expectedRevision":1,"title":"","itemChanges":[]`, false},
	} {
		raw := json.RawMessage(`{"repository":"space",` + tc.fields + "}")
		params := requests[tc.id].fields()
		_, a := commandschema.SubmittedFields(raw, params, writeLimit)
		_, b := commandschema.InputFields(raw, params)
		if (a == nil) != tc.good || (b == nil) != tc.good {
			t.Fatal(tc, a, b)
		}
	}
	h := storeHost(t)
	for _, raw := range []string{`{"repository":"x","repository":"s"}`, `{"repository":"s","page":"p","kind":"todo","statusWrite":true}`, `{"repository":"s","page":"p","limit":null}`} {
		_, _, code := Authorize(h.access.Store, "todo.list", []byte(raw), "invalid", nil)
		if code != "invalid_arguments" {
			t.Fatal(raw, code)
		}
	}
	if len(WriteIDs()) != 21 {
		t.Fatal("added query or navigation as write")
	}
}
