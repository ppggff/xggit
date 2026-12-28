package about

import (
	"encoding/json"
	"xggit/internal/cmdexec"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"
)

type aboutCloseInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Panel           string `json:"panel,omitempty"`
}

type Command struct {
	ID        string
	Arguments json.RawMessage
}

// ResolveAction accepts only controls actually offered by this window.
// The UI never supplies a URL or a command name.
func (s State) ResolveAction(run string, v updatesview.Values, action updatesui.Action) (Command, bool) {
	if !s.Open() || v.Token != s.Token(run) || action.Scene != v.Scene || action.Token != v.Token {
		return Command{}, false
	}
	switch {
	case action.Kind == updatesview.Close && (action.Source == "button" || action.Source == "internal"):
		return Command{"panel.close", cmdexec.EncodeArgs(aboutCloseInput{Panel: "about", ProjectionToken: v.Token})}, true
	case action.Source == "link" && ((action.Kind == v.Project.Kind && action.Key == v.Project.Key) || (action.Kind == v.Releases.Kind && action.Key == v.Releases.Key)):
		raw, _ := json.Marshal(LinkRequest{Target: action.Key, Token: v.Token})
		return Command{"about.link", raw}, true
	}
	return Command{}, false
}

func (s State) AfterAction(result cmdexec.Result) State {
	if result.Error != nil {
		return s.WithFailure(result.Error.Message)
	}
	return s.WithFailure("")
}
