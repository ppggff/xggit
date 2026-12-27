package panels

import (
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

type DraftRequest struct {
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Target          string              `json:"target,omitempty"`
}

func LocalFields() []string { return []string{"path"} }
func SSHFields() []string {
	return []string{"host", "path", "user", "port", "git", "python", "adapter"}
}
func editDraft(h Host, args DraftRequest) (feature.Intent[Host], error) {
	panel, fields := "repository", LocalFields()
	switch args.Target {
	case "local":
	case "ssh":
		panel, fields = "ssh", SSHFields()
	default:
		return nil, fmt.Errorf("打开仓库草稿类型无效")
	}
	if token := h.DraftToken(panel); args.ProjectionToken != "" && args.ProjectionToken != token {
		return nil, fmt.Errorf("草稿已变化，请重新查询")
	}
	if len(args.Fields) == 0 || len(args.Fields) > len(fields) {
		return nil, fmt.Errorf("请提供有效的表单草稿")
	}
	seen := map[string]bool{}
	for _, f := range args.Fields {
		if seen[f.Name] || !slices.Contains(fields, f.Name) {
			return nil, fmt.Errorf("未知或重复的草稿字段：%s", f.Name)
		}
		seen[f.Name] = true
	}
	return h.EditDraft(args)
}
func DraftFact(panel, target string, value any, visible bool) *feature.PanelSummary {
	return &feature.PanelSummary{Panel: panel, Selected: target, Visible: visible, Key: cmdkernel.Key(value)}
}
