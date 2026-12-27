package tasks

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Job describes one matching command slot. Ref is meaningful only in the
// snapshot supplied by this host for the current preparation.
type Job struct {
	Ref                                               int
	Application, Front, MatchesRepository, PageScoped bool
	Page                                              string
	Busy                                              bool
	Generation                                        uint64
}

func (j Job) matches(args CancelJob) bool {
	if j.Application {
		return args.Repository == "" && args.Page == ""
	}
	if args.Repository != "" {
		if !j.MatchesRepository {
			return false
		}
	} else if args.Page == "" && !j.Front {
		return false
	}
	if j.PageScoped {
		return args.Page != "" && j.Page == args.Page
	}
	return args.Page == ""
}

type Selection struct {
	ref        int
	generation uint64
	cascade    bool
}

func (v Selection) Index() int         { return v.ref }
func (v Selection) Generation() uint64 { return v.generation }
func (v Selection) Cascade() bool      { return v.cascade }

// Page lists only reads that page.cancel can reach, with repository jobs
// already limited to their owning page. The order is also the cascade policy.
type Page struct {
	ID, Repository                                                                 string
	Tag, Locate, Recent, Location, Source, History, Detail, File, Statistics, Tree bool
}

func (p Page) job(target string) string {
	switch target {
	case "tag":
		if p.Tag && p.History {
			return "history"
		}
	case "tree":
		if p.Tree {
			return "tree"
		}
	default:
		switch {
		case p.Locate:
			return "locate"
		case p.Recent:
			return "recent-page"
		case p.Location:
			return "page-location"
		case p.Source:
			return "page-source"
		case p.History:
			return "history"
		case p.Detail:
			return "detail"
		case p.File:
			return "file"
		case p.Statistics:
			return "file-statistics"
		case p.Tree:
			return "tree"
		}
	}
	return ""
}

// Effects projects the one job captured at admission and its requested
// cancellation. Completion is still decided by the owner of the live job.
func Effects(target cmdkernel.Target, owner cmdkernel.Owner) ([]cmdkernel.Effect, error) {
	jobs := feature.TasksFact.In(target)
	if jobs == nil || len(*jobs) != 1 {
		return nil, fmt.Errorf("缺少取消目标合同")
	}
	before := (*jobs)[0]
	after := before
	after.Requested = true
	fact := func(task *feature.TaskSummary) cmdkernel.Target {
		return cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.TaskFact.Of(task)}}
	}
	return []cmdkernel.Effect{{Kind: "task.cancel.requested", Before: fact(&before), After: fact(&after)}}, nil
}
