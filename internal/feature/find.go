package feature

// Find is the shared, text-free match summary for a mounted reader.
type Find struct {
	Open          bool   `json:"open"`
	Query         string `json:"query"`
	CaseSensitive bool   `json:"caseSensitive"`
	WholeWord     bool   `json:"wholeWord"`
	Regexp        bool   `json:"regexp"`
	InSelection   bool   `json:"inSelection"`
	Matches       int    `json:"matches"`
	Current       int    `json:"current"`
	Error         string `json:"error,omitempty"`
}
