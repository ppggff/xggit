package search

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

const changed = "search.record.applied"

var errArguments = errors.New("偏好操作参数无效")

// RecordStore is what the records need from the application. It is bound to the
// repository that a command names.
type RecordStore interface {
	// Ready says why the repository cannot be changed now.
	Ready() error
	// Guard is empty once the repository is closed.
	Guard() cmdkernel.Guard
	Records() []Record
	// Save writes the settings and returns how to show them.
	Save([]Record) (install func(), err error)
}

// Manage is the arguments of search.record.manage. The application has already
// used Repository to find the repository.
type Manage struct {
	Mode       string `json:"mode"`
	Target     string `json:"target,omitempty"`
	Repository string `json:"repository,omitempty"`
}

func (args Manage) change(list []Record) ([]Record, error) {
	at := index(list, args.Target)
	if args.Mode == "clear-recent" {
		if args.Target != "" {
			return nil, errArguments
		}
		return slices.DeleteFunc(slices.Clone(list), func(r Record) bool { return !r.Starred }), nil
	}
	if !slices.Contains([]string{"star", "unstar", "delete"}, args.Mode) || args.Target == "" {
		return nil, errArguments
	}
	if at < 0 {
		return nil, fmt.Errorf("搜索记录已不存在")
	}
	next := slices.Clone(list)
	if args.Mode == "delete" {
		return slices.Delete(next, at, at+1), nil
	}
	next[at].Starred = args.Mode == "star"
	return next, nil
}

// manage is one admitted command. It changes the records as they are when the
// command is carried out.
type manage struct {
	guard  cmdkernel.Guard
	target cmdkernel.Target
	args   Manage
}

func prepareManage(h Host, args Manage) (feature.Intent[Host], error) {
	records := h.SavedSearches()
	if err := records.Ready(); err != nil {
		return nil, err
	}
	next, err := args.change(records.Records())
	if err != nil {
		return nil, err
	}
	v := &manage{guard: records.Guard(), args: args}
	v.target = v.describe(next)
	return v, nil
}

func (v *manage) describe(list []Record) cmdkernel.Target {
	return cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{RecordFact.Of(Describe(list, v.args.Target))}}
}

func (v *manage) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.target, Guard: v.guard, Release: func() { v.args, v.target = Manage{}, cmdkernel.Target{} }}, nil
}

func (v *manage) Apply(h Host, e *cmdexec.Execution) error {
	records := h.SavedSearches()
	live := records.Guard()
	if !v.guard.Matches(live) {
		return fmt.Errorf("仓库目标已变化，请重新选择")
	}
	old := records.Records()
	next, err := v.args.change(old)
	if err != nil || reflect.DeepEqual(old, next) {
		return err
	}
	if err := e.Kernel.RequireEffects(changed); err != nil {
		return err
	}
	install, err := h.SavedSearches().Save(next)
	if err != nil {
		return fmt.Errorf("保存设置失败：%w", err)
	}
	return e.Kernel.CommitGuard(v.guard, live, []cmdkernel.Effect{{Kind: changed, Before: v.describe(old), After: v.describe(next)}}, func() cmdkernel.StateToken {
		install()
		return h.StateToken()
	})
}

// Asks reports whether the form of search.record.manage shows an argument,
// given the others.
func Asks(argument string, values map[string]string) bool {
	return argument != "target" || values["mode"] != "clear-recent"
}
