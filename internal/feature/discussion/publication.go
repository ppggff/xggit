package discussion

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"xggit/internal/collaboration"
)

// Caller exists only during one authenticated query or command. Neither
// the caller nor verified source evidence is a public command argument.
type Caller struct {
	IntentID      string
	Actor         *collaboration.Actor
	StatusAllowed bool
	publication   *verifiedPublication
}

type verifiedPublication struct {
	id               string
	public, resolved collaboration.Request
}

// PublicationRequest projects the public arguments of a verified CLI write.
// The installed source, excerpt, authors and private replay keys must come
// from the resolved invocation, never from a form, sequence or JSON request.
func PublicationRequest(actor collaboration.Actor, id string, r collaboration.Request) (Caller, json.RawMessage, error) {
	r.ItemChanges = slices.Clone(r.ItemChanges)
	public := r
	public.CLISourceRef, public.CLICompositeKey = "", ""
	public.ItemChanges = append([]collaboration.TodoItemChange(nil), r.ItemChanges...)
	for i := range public.ItemChanges {
		item := public.ItemChanges[i].Item
		public.ItemChanges[i].Item = collaboration.TodoItem{Kind: item.Kind, Target: item.Target, Note: item.Note}
	}
	raw, err := json.Marshal(public)
	if err != nil {
		return Caller{}, nil, err
	}
	return Caller{Actor: &actor, publication: &verifiedPublication{id, public, r}}, raw, nil
}

func (v *verifiedPublication) restore(id string, r collaboration.Request) (collaboration.Request, error) {
	if v.id != id || !reflect.DeepEqual(v.public, r) {
		return collaboration.Request{}, fmt.Errorf("后台协作请求与已核验内容不符")
	}
	return v.resolved, nil
}
