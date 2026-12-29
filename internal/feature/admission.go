package feature

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

// CommandInput is the admission envelope. Parameters are decoded only by
// the registered feature. Explicit page policies can consult three selectors
// without inheriting unrelated arguments from the transport.
type CommandInput struct {
	Repository, Page   string
	Panel, Scope, Kind string
	Present            map[string]bool
	DomainRaw          json.RawMessage
}

func (v CommandInput) Address() cmdexec.Address {
	return cmdexec.Address{Repository: v.Repository, Page: v.Page}
}

func (v CommandInput) NeedsPage(required bool, policy func(panel, scope, kind string) bool) bool {
	if policy != nil {
		return policy(v.Panel, v.Scope, v.Kind)
	}
	return required
}

// ParseCommandInput validates the envelope. Only the owning feature can
// decide how to interpret its domain arguments.
func ParseCommandInput(raw json.RawMessage, params []Parameter, limit int, model reflect.Type, early, explicit bool) (CommandInput, error) {
	var args CommandInput
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	fields, err := commandschema.SubmittedFields(raw, params, limit)
	if err != nil {
		return args, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if model == nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	args.DomainRaw = raw
	if early && commandschema.StrictJSON(raw, reflect.New(model).Interface()) != nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	for _, p := range params {
		var value bool
		if v := fields[p.Name]; p.Type == "boolean" && v != nil && json.Unmarshal(v, &value) != nil {
			return args, fmt.Errorf("命令参数类型无效")
		}
	}
	// Only commands with an explicit target policy consult these selectors
	// at admission. Other parameters belong to the registered decoder.
	if explicit {
		if v := fields["scope"]; v != nil {
			_ = json.Unmarshal(v, &args.Scope)
		}
		if v := fields["kind"]; v != nil {
			_ = json.Unmarshal(v, &args.Kind)
		}
		if v := fields["panel"]; v != nil {
			_ = json.Unmarshal(v, &args.Panel)
		}
	}
	var target cmdexec.Address
	if err := dec.Decode(&target); err != nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return args, fmt.Errorf("命令参数包含多余内容")
	}
	args.Repository, args.Page = target.Repository, target.Page
	args.Present = map[string]bool{}
	for key := range fields {
		args.Present[key] = true
	}
	return args, nil
}

// Admit resolves named pages first. A command that resolves an explicit
// target in its own preparation must not depend on the foreground page.
func (v CommandInput) Admit(needsPage bool, policy Admission, resolve func(cmdexec.Address) error, disabled func() string) *cmdkernel.Error {
	if needsPage {
		if v.Page == "" {
			return &cmdkernel.Error{Code: "invalid_arguments", Message: "请明确指定页面 ID"}
		}
		if err := resolve(v.Address()); err != nil {
			return &cmdkernel.Error{Code: "invalid_target", Message: err.Error()}
		}
	}
	if policy.Foreground(v.Repository != "" || v.Page != "") {
		if reason := disabled(); reason != "" {
			return &cmdkernel.Error{Code: "unavailable", Message: reason}
		}
	}
	return nil
}

// AddressFields reads only parameter names. The frame supplies both
// address values at dispatch; no event can choose the repository or page.
func AddressFields(parameters []Parameter) (repository, page bool) {
	for _, parameter := range parameters {
		switch parameter.Name {
		case "repository":
			repository = true
		case "page":
			page = true
		}
	}
	return
}
