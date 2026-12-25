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

// Host is what the records need from the application. It is bound to the
// repository that a command names.
type Host interface {
	feature.Host
	// Ready says why the repository cannot be changed now.
	Ready() error
	// Guard is empty once the repository is closed.
	Guard() cmdkernel.Guard
	Records() []Record
	// Save writes the settings and returns how to show them.
	Save([]Record) (install func(), err error)
}

// Feature registers the commands on the record of earlier searches. Those of a
// page of results are in Pages.
func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name: "search",
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "search.record.manage", Title: "管理搜索记录", Action: "search-record",
				Parameters: []feature.Parameter{
					{Name: "mode", Title: "记录操作", Type: "string", Required: true, Enum: []string{"star", "unstar", "delete", "clear-recent"}},
					{Name: "target", Title: "搜索记录 ID", Type: "string"},
					{Name: "repository", Title: "仓库身份", Type: "string"},
				},
				Needs: feature.NeedsRepository, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase,
				State: feature.StateRepositoryPreferences, Result: feature.ResultPreferences,
			}, prepareManage),
		},
	}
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
	if err := h.Ready(); err != nil {
		return nil, err
	}
	next, err := args.change(h.Records())
	if err != nil {
		return nil, err
	}
	v := &manage{guard: h.Guard(), args: args}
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
	live := h.Guard()
	if !v.guard.Matches(live) {
		return fmt.Errorf("仓库目标已变化，请重新选择")
	}
	old := h.Records()
	next, err := v.args.change(old)
	if err != nil || reflect.DeepEqual(old, next) {
		return err
	}
	if err := e.Kernel.RequireEffects(changed); err != nil {
		return err
	}
	install, err := h.Save(next)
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
