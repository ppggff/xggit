package tag

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Content is what was read about a tag. The zero value means nothing was.
type Content struct {
	info   gitread.TagInfo
	loaded bool
}

// Object names a Git object in receipts and queries, never its message.
type Object struct {
	OID        string `json:"oid"`
	Type       string `json:"type"`
	Target     string `json:"target"`
	TargetType string `json:"targetType"`
	Annotated  bool   `json:"annotated"`
}

var ObjectFact = cmdkernel.NewFact[Object](380, "object")

// Read reads the target's object. The name is only a label by now.
func Read(ctx context.Context, repo *gitread.Repo, target Target) (Content, error) {
	info, err := repo.TagInfo(ctx, target.Object)
	if err != nil {
		return Content{}, err
	}
	return ContentOf(info, target.Name), nil
}

// ContentOf keeps what was read under the name it was opened by.
func ContentOf(info gitread.TagInfo, name string) Content {
	info.Name = name
	return Content{info: info, loaded: true}
}

func (c Content) Loaded() bool { return c.loaded }

func (c Content) Info() gitread.TagInfo { return c.info }

// Shows reports whether this is the content of the target.
func (c Content) Shows(v Target) bool {
	return c.loaded && strings.EqualFold(c.info.OID, v.Object) && c.info.Name == v.Name
}

// Object is nil before the content is loaded.
func (c Content) Object() *Object {
	if !c.loaded {
		return nil
	}
	v := &Object{OID: c.info.OID, Type: c.info.TargetType, Target: c.info.Target, TargetType: c.info.TargetType, Annotated: c.info.Annotated}
	if v.Annotated {
		v.Type = "tag"
	}
	return v
}

// Raw reports an object that was opened by its ID instead of by a tag.
func (c Content) Raw() bool {
	return c.loaded && !c.info.Annotated && c.info.Name == c.info.OID && c.info.OID != ""
}

// Label says what kind of object a raw one is.
func (c Content) Label() string {
	switch c.info.TargetType {
	case "blob":
		return "文件内容对象"
	case "tree":
		return "目录树对象"
	case "commit":
		return "提交对象"
	}
	return "Git 对象"
}

// TagID is the ID of the tag object, which only an annotated tag has.
func (c Content) TagID() (string, error) {
	if !c.loaded {
		return "", fmt.Errorf("标签尚未读取")
	}
	if !c.info.Annotated {
		return "", fmt.Errorf("轻量标签没有独立标签对象")
	}
	return c.info.OID, nil
}

// TargetID is the ID of the object the tag points to.
func (c Content) TargetID() (string, error) {
	if !c.loaded {
		return "", fmt.Errorf("标签尚未读取")
	}
	return c.info.Target, nil
}

func taggerLabel(raw string) string {
	at := strings.LastIndex(raw, "> ")
	if at < 0 {
		return raw
	}
	fields := strings.Fields(raw[at+2:])
	if len(fields) != 2 {
		return raw
	}
	stamp, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return raw
	}
	return raw[:at+1] + " · " + time.Unix(stamp, 0).Format("2006-01-02 15:04 -07:00")
}

// Summary is what the state query shows of a page.
type Summary struct {
	Name      string  `json:"name"`
	Revision  string  `json:"revision"`
	Loaded    bool    `json:"loaded"`
	Object    *Object `json:"object,omitempty"`
	RequestID string  `json:"requestId,omitempty"` // the command still reading it
}

func Summarize(v Target, c Content, request string) *Summary {
	return &Summary{Name: v.Name, Revision: v.Object, Loaded: c.loaded, Object: c.Object(), RequestID: request}
}

// CopyID chooses between the tag object and the object it names.
func CopyID(t Content, object bool) (string, string, error) {
	id := t.TargetID
	if object {
		id = t.TagID
	}
	text, err := id()
	if err != nil {
		return "", "", err
	}
	return t.Info().Name, text, nil
}
