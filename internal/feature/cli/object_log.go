package cli

import (
	"fmt"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
)

// ObjectLog contains only the addresses of recent object commands. A missing
// command remains distinguishable from a never issued ID until the next
// successful submission prunes expired entries.
type ObjectLog struct{ addresses map[string]string }

func (l ObjectLog) Record(result cmdexec.Result, uri string, retained func(string) bool) (ObjectLog, automation.Response) {
	if result.Error != nil {
		return l, Failure(result.Error.Code, fmt.Errorf("%s", result.Error.Message))
	}
	if result.RequestID == "" {
		return l, Error("target_unavailable")
	}
	next := make(map[string]string, len(l.addresses)+1)
	for id, old := range l.addresses {
		if retained(id) {
			next[id] = old
		}
	}
	next[result.RequestID] = uri
	return ObjectLog{next}, automation.Response{}
}

type ExecuteView func(automation.Request, automation.UIRequest) automation.Response

func (l ObjectLog) Result(req automation.Request, id string, show ShowLog, ui ExecuteView,
	lookup func(string) (cmdexec.Result, bool), current func() Data, at func(page, commit string) bool) automation.Response {
	uri, ok := l.addresses[id]
	if !ok {
		if !show.Contains(id) {
			return Error("not_found")
		}
		req.Method = "cli.ui.result"
		return ui(req, automation.UIRequest{Operation: id})
	}
	res, ok := lookup(id)
	if !ok {
		return Error("operation_expired")
	}
	if res.Error != nil {
		return Failure(res.Error.Code, fmt.Errorf("%s", res.Error.Message))
	}
	out := Data{"operationId": id, "command": res.CommandID, "status": res.Status, "address": uri}
	if res.Status == "completed" {
		out["current"] = current()
		for _, receipt := range res.Receipts {
			for _, effect := range receipt.Effects {
				if effect.Kind == "history.location.applied" && len(effect.After.ObjectIDs) == 1 {
					page, oid := effect.After.DestinationPageID, effect.After.ObjectIDs[0]
					out["arrivedTarget"] = Data{"page": page, "commit": oid}
					out["stillCurrent"] = at(page, oid)
				}
			}
		}
	}
	return ObjectOK(out)
}

func OpenReference(req automation.Request, ref, view string, execute ExecuteView) automation.Response {
	req.Method = "cli.ui.show"
	return execute(req, automation.UIRequest{Target: ref, View: view})
}

func CurrentObject(instance, repo, page, kind, commit string, state func(automation.Request, automation.UIRequest, Scope, bool) automation.Response, path func() string) Data {
	g := ForRepository(repo)
	// Use the same displayed vs selected snapshot as ui state. Empty pages
	// and pending file loads must not claim a commit is displayed.
	snapshot := ObjectMap(state(automation.Request{Instance: instance, Local: true}, automation.UIRequest{Page: page}, g, true))
	return Data{"repository": repo, "page": page, "kind": kind, "commit": commit, "path": path(), "viewToken": snapshot["viewToken"], "readiness": snapshot["readiness"], "selectedTarget": snapshot["selectedTarget"], "displayedTarget": snapshot["displayedTarget"]}
}
