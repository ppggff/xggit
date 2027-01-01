// Package tasks selects a running job. Task handles live on the owner
// thread and cannot be stored with a page or restored after a restart.
package tasks

import (
	"fmt"
	"strconv"
	"xggit/internal/feature"
)

const (
	lifetime feature.StateID        = "task-lifetime"
	anyTask  feature.AvailabilityID = "any-task"
	pageTask feature.AvailabilityID = "page-cancel"
)

type Host interface {
	feature.Host
	Running() bool
	PageCancellationTarget() Page
	TaskCandidates(job, repository string) []Job
	BindCancellation(Selection) (feature.Intent[Host], error)
}

func Feature() feature.Feature[Host] {
	text := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	return feature.Feature[Host]{
		Name:   "tasks",
		States: []feature.StateContract{{ID: string(lifetime), Owners: []string{"current-run"}, Fields: []string{"jobs", "updates", "diagnostics", "commandSequences"}, Default: "当前运行无旧任务；原execution/target/job代次/Binding限定寿命", Save: "不保存任务/取消意图为待执行动作；实际记录按原operation存储", SaveFailure: "保实际事实与原事务取消结算，不伪造业务成功", Restore: "不恢复旧执行/PID/取消请求；独立读取按保存目标重新取得资源"}},
		Rules:  []feature.Rule[Host]{{ID: anyTask, Unavailable: taskUnavailable}, {ID: pageTask, Unavailable: pageUnavailable}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "task.cancel", Outcomes: feature.Publishes("task.cancel.requested"), Target: feature.TargetPolicy{Subject: feature.ActiveTasks.Fixed}, Exports: feature.PageExports(), Title: "取消任务", Action: "cancel-read", Admission: feature.AdmitResolved, Availability: anyTask, State: lifetime, Result: feature.ResultCancel, CheckTypes: true,
				Parameters: []feature.Parameter{text("job", "任务名称", true), text("repository", "仓库身份", false), text("page", "页面 ID", false), text("generation", "任务代次", false)}}, cancelTask),
			feature.NewCommand(feature.Definition{ID: "page.cancel", Outcomes: feature.Publishes("task.cancel.requested"), Title: "取消读取", Action: "cancel-read", Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: pageTask, State: lifetime, Result: feature.ResultCancel, CheckTypes: true, CheckTargetFirst: true,
				Parameters: []feature.Parameter{{Name: "target", Title: "取消目标", Type: "string", Enum: []string{"tree", "tag"}}, text("repository", "仓库身份", false), text("page", "页面 ID", false)}}, cancelPage),
		},
	}
}

type CancelJob struct {
	Job        string `json:"job,omitempty"`
	Generation string `json:"generation,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}
type CancelPage struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
}

const idle = "当前没有可取消的读取"

func taskUnavailable(h Host, _ feature.Question) string {
	if !h.Running() {
		return idle
	}
	return ""
}
func pageUnavailable(h Host, _ feature.Question) string {
	if h.PageCancellationTarget().job("") == "" {
		return idle
	}
	return ""
}

func cancelTask(h Host, args CancelJob) (feature.Intent[Host], error) {
	return resolve(h, args, false)
}
func cancelPage(h Host, args CancelPage) (feature.Intent[Host], error) {
	p := h.PageCancellationTarget()
	if p.ID == "" {
		return nil, fmt.Errorf("请先打开仓库")
	}
	name := p.job(args.Target)
	if name == "" {
		return nil, fmt.Errorf(idle)
	}
	request := CancelJob{Job: name, Repository: p.Repository}
	if name != "locate" && name != "recent-page" {
		request.Page = p.ID
	}
	return resolve(h, request, args.Target == "")
}
func resolve(h Host, args CancelJob, cascade bool) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	jobs := h.TaskCandidates(args.Job, args.Repository)
	chosen := -1
	for i, j := range jobs {
		if !j.matches(args) {
			continue
		}
		if chosen >= 0 {
			return nil, fmt.Errorf("任务目标不唯一或已变化，请重新查询")
		}
		chosen = i
	}
	if chosen < 0 {
		return nil, fmt.Errorf("任务目标不唯一或已变化，请重新查询")
	}
	job := jobs[chosen]
	if !job.Busy {
		return nil, fmt.Errorf(idle)
	}
	if args.Generation != "" {
		n, err := strconv.ParseUint(args.Generation, 10, 64)
		if err != nil || n != job.Generation {
			return nil, fmt.Errorf("任务已变化，请重新查询")
		}
	}
	return h.BindCancellation(Selection{job.Ref, job.Generation, cascade})
}
