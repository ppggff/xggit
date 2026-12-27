package tag

import (
	"encoding/json"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/pageview"
)

// Frame is what the application adds to draw a page.
type Frame struct {
	Repository, Page string // the page its commands name
	// Values with the scene, the token, the document, the error and the position.
	Values pageview.TagValues
	Text   func(string) string
	// Style is an empty control in the colors of an icon.
	Style func(icon string) pageview.Control
	Icons []pageview.Icon
}

// Action is the command behind a control.
type Action struct {
	Command   string
	Arguments json.RawMessage
}

// View describes the page, and the commands of its controls by their keys.
func View(target Target, content Content, f Frame) (pageview.Tag, map[string]Action) {
	actions := map[string]Action{}
	control := func(label, icon, command string, args controlInput) pageview.Control {
		args.Repository, args.Page = f.Repository, f.Page
		v := f.Style(icon)
		v.Key, v.Label, v.Tooltip, v.Icon = command+":"+cmdkernel.Key(args), f.Text(label), f.Text(label), icon
		actions[v.Key] = Action{command, cmdexec.EncodeArgs(args)}
		return v
	}
	v := f.Values
	if content.Shows(target) {
		info := content.info
		v.Ready = true
		v.Info = pageview.TagInfo{Name: strings.TrimPrefix(info.Name, "refs/tags/"), OID: info.OID, Target: info.Target, TargetType: info.TargetType, Tagger: taggerLabel(info.Tagger), Message: info.Message, Annotated: info.Annotated}
		copyTarget := "复制目标对象"
		if content.Raw() {
			v.Info.Raw, v.Info.Name = true, f.Text(content.Label())
			copyTarget = "复制对象 ID"
		}
		v.CopyObject = control("复制标签对象", "hash", "clipboard.copy", controlInput{Kind: "tag-object", Target: info.Name})
		v.CopyTarget = control(copyTarget, "hash", "clipboard.copy", controlInput{Kind: "tag-target", Target: info.Name})
		if info.TargetType == "commit" {
			v.Locate = control("定位到提交", "", "history.locate", controlInput{Target: info.Target})
		}
	}
	labels := []pageview.Label{}
	for _, entry := range []struct{ key, text string }{{"lightweight", "轻量标签"}, {"annotated", "附注标签"}, {"object", "标签对象："}, {"target", "目标："}, {"not-commit", "此标签不指向提交"}, {"raw-object", "此对象没有可直接定位的提交"}} {
		labels = append(labels, pageview.Label{Key: entry.key, Text: f.Text(entry.text)})
	}
	return pageview.NewTag(v, labels, f.Icons), actions
}

// controlInput carries only the choices this view can submit.
type controlInput struct {
	cmdexec.Empty
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Kind       string `json:"kind,omitempty"`
}
