package compare

// Options is what a query tells about the comparison of a page.
type Options struct {
	Metadata        bool         `json:"metadata,omitempty"`
	InspectedCommit string       `json:"inspectedCommit,omitempty"`
	SwapAvailable   bool         `json:"swapAvailable"`
	Parent          int          `json:"parent"` // one based, zero when inapplicable
	ParentCount     int          `json:"parentCount"`
	Part            string       `json:"part,omitempty"`
	Parts           []string     `json:"parts,omitempty"`
	Endpoints       []Endpoint   `json:"endpoints,omitempty"`
	OnlyItems       bool         `json:"onlyItems,omitempty"`
	History         *Observation `json:"history,omitempty"`
}

type Endpoint struct {
	Side    string `json:"side"`
	OID     string `json:"oid"`
	Subject string `json:"subject,omitempty"`
}

func (p Page) Options() *Options {
	v := &Options{SwapAvailable: p.SwapBlocked() == ""}
	if pair, commits, paired := p.Compared(); paired {
		v.Endpoints = []Endpoint{{"old", pair.Old, commits[0].Subject()}, {"new", pair.New, commits[1].Subject()}}
		if p.State.visit != nil {
			v.InspectedCommit = p.Commit.OID
		}
		v.Metadata, v.OnlyItems, v.History = p.State.metadata, p.State.only, p.Observe()
	}
	if len(p.Parts) > 0 {
		v.Parts = append(v.Parts, Parts[:min(len(Parts), len(p.Parts))]...)
		if part := p.Configured.Part; part >= 0 && part < len(v.Parts) {
			v.Part = v.Parts[part]
		}
	} else if len(p.Commit.Parents) > 1 && !p.Pair && (!p.Fixed || p.State.visit != nil) {
		v.Parent, v.ParentCount = p.Configured.Parent, len(p.Commit.Parents)
	}
	return v
}
