package about

import (
	"fmt"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Host is what the window needs from the application.
type Host interface {
	feature.Host
	About() State
	// Browser opens a page outside the application; nil when there is none.
	Browser() func(url string) error
}

// Feature is everything the window adds to the application.
func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name:   "about",
		States: []feature.StateContract{contract},
		Rules:  []feature.Rule[Host]{{ID: linkRules, Unavailable: linkUnavailable}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "about.link", Outcomes: feature.Publishes("about.link.opened"), Title: "打开关于面板链接", Action: "open-link",
				Parameters: []feature.Parameter{
					{Name: "target", Title: "链接目标", Type: "string", Required: true, Enum: []string{"repository", "releases"}},
					{Name: "projectionToken", Title: "关于面板版本", Type: "string"},
				},
				Admission: feature.AdmitResolved, Availability: linkRules, State: StateID, Result: feature.ResultExternal,
				ApplicationControl: true,
			}, prepareLink),
		},
	}
}

const linkRules feature.AvailabilityID = "about-link"

// LinkRequest is the arguments of about.link.
type LinkRequest struct {
	Target string `json:"target"`
	Token  string `json:"projectionToken,omitempty"`
}

type link struct {
	token, url string
	target     cmdkernel.Target
}

func linkUnavailable(h Host, _ feature.Question) string {
	if !h.About().Open() {
		return "请先打开关于 xggit"
	}
	return ""
}

func prepareLink(h Host, args LinkRequest) (feature.Intent[Host], error) {
	state := h.About()
	token := state.Token(h.Run())
	if token == "" || args.Token != "" && args.Token != token {
		return nil, fmt.Errorf("%s", h.Text("原关于面板已变化"))
	}
	v := &link{token: token}
	switch args.Target {
	case "repository":
		v.url = buildinfo.RepositoryURL
	case "releases":
		v.url = buildinfo.RepositoryURL + "/releases"
	default:
		return nil, fmt.Errorf("%s", h.Text("未知的关于面板链接"))
	}
	v.target = cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "about", Visible: true, Session: state.Session(), Selected: args.Target})}}
	return v, nil
}

func (v *link) Start(Host) (feature.Start, error) { return feature.Start{Target: v.target}, nil }

func (v *link) Apply(h Host, e *cmdexec.Execution) error {
	if h.Closing() || v.token != h.About().Token(h.Run()) || !e.Kernel.CheckContext() {
		return fmt.Errorf("%s", h.Text("原关于面板已变化"))
	}
	const effect = "about.link.opened"
	if err := e.Kernel.RequireEffects(effect); err != nil {
		return err
	}
	open := h.Browser()
	if open == nil {
		return fmt.Errorf("%s", h.Text("无法打开浏览器"))
	}
	if err := open(v.url); err != nil {
		return fmt.Errorf("%s: %w", h.Text("无法打开浏览器"), err)
	}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: effect, After: v.target}}, h.StateToken)
}
