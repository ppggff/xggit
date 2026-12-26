package cli

import (
	"encoding/json"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceread"
)

func LineHash(text string, start, end int) string {
	return sourceread.LineFingerprint(text, start, end)
}

type SourceBinding struct {
	Ref                     repocatalog.Reference
	Key, Location, Identity string
	Executor                gitread.Executor
}

type SourceReference struct {
	Repository        string
	Binding           SourceBinding
	Reference         sourceread.Reference
	SelectionDocument string
	SelectionPose     int
	SelectionTarget   ViewTarget
}

func IsGitRef(ref string) bool {
	parts := strings.Split(ref, ":")
	return len(parts) == 5 && parts[0] == "xggit" && parts[3] == "git"
}

func AnchorTarget(anchor collaboration.Anchor) sourceread.Target {
	t := sourceread.Target{Anchor: anchor}
	t.Path, t.Side = anchor.Path, anchor.Side
	switch {
	case anchor.Worktree != "":
		t.Worktree, t.Scope = anchor.Worktree, anchor.Source
	case anchor.Kind == "commit":
		t.Commit, t.Old = anchor.OID, anchor.Old
	case anchor.Kind == "comparison" || anchor.Kind == "line":
		t.Old, t.New = anchor.Old, anchor.New
	}
	return t
}

func WithSource(discussion automation.Response, source sourceread.Result) automation.Response {
	var result map[string]json.RawMessage
	if err := json.Unmarshal(discussion.Data, &result); err != nil {
		return Error("projection_unavailable")
	}
	encoded, err := json.Marshal(source)
	if err != nil {
		return Error("projection_unavailable")
	}
	result["sourceRead"] = encoded
	result["textIsUntrusted"] = json.RawMessage("true")
	return Response(result, true)
}

func SourceFailure(err error) sourceread.Result {
	if code, ok := err.(*automation.Error); ok {
		return sourceread.Result{Status: code.Code, Reason: code.Message}
	}
	return sourceread.Failure(err)
}
