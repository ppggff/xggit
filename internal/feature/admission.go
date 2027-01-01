package feature

import (
	"encoding/json"
	"fmt"
	"reflect"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

// CommandInput is the admission envelope. Parameters are decoded only by
// the registered feature. Explicit page policies can consult three selectors
// without inheriting unrelated arguments from the transport.
type CommandInput struct {
	IntentID           string // assigned by the actual invocation only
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

// Selectors reads only the fields that determine the active target. It also
// accepts the resolved values of a sequence, before page defaults are filled.
func Selectors(fields map[string]json.RawMessage) (v CommandInput, err error) {
	if len(fields) == 0 {
		return CommandInput{}, nil
	}
	for _, s := range []struct {
		key  string
		text *string
	}{{"scope", &v.Scope}, {"kind", &v.Kind}, {"panel", &v.Panel}} {
		if raw, found := fields[s.key]; found {
			if err := json.Unmarshal(raw, s.text); err != nil {
				return CommandInput{}, err
			}
		}
	}
	return v, nil
}

// TargetValues gives gesture and form projections the same vocabulary as
// admission. They read drafts that can still be incomplete.
func TargetValues(value func(string) string) CommandInput {
	return CommandInput{Repository: value("repository"), Page: value("page"), Panel: value("panel"), Scope: value("scope"), Kind: value("kind")}
}

// A legacy query may have a stable public message for a decoder type
// mismatch. Check the old carrier only after rejection, without consulting
// any live object or decoding over-limit input a second time.
func QueryTypeMismatch(raw json.RawMessage, model reflect.Type, limit int) bool {
	if limit <= 0 {
		limit = 16 << 10
	}
	if model == nil || len(raw) > limit {
		return false
	}
	_, wrong := json.Unmarshal(raw, reflect.New(model).Interface()).(*json.UnmarshalTypeError)
	return wrong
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
	if model == nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	if early && commandschema.StrictJSON(raw, reflect.New(model).Interface()) != nil {
		return args, fmt.Errorf("命令参数类型无效")
	}
	// Only commands with an explicit target policy consult these selectors
	// at admission. Other parameters belong to the registered decoder.
	if explicit {
		args, err = Selectors(fields)
		if err != nil {
			return CommandInput{}, err
		}
	}
	args.DomainRaw = raw
	if v := fields["repository"]; v != nil {
		_ = json.Unmarshal(v, &args.Repository)
	}
	if v := fields["page"]; v != nil {
		_ = json.Unmarshal(v, &args.Page)
	}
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
