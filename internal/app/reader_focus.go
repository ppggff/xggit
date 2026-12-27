package app

// Cross-feature coordination. Deliver reader focus to a matching document or panel once.

type readerFocusRequest struct {
	Token, Kind string
	Serial      uint64
}

func (a *App) requestReaderFocus(identity, kind string) {
	a.readerFocus = readerFocusRequest{Token: identity, Kind: kind, Serial: a.readerFocus.Serial + 1}
}

func (a *App) consumeReaderFocus(consumed uint64, identity string) {
	if consumed != 0 && consumed == a.readerFocus.Serial && a.readerFocus.Token == identity {
		a.readerFocus.Token, a.readerFocus.Kind = "", ""
	}
}

// A document frame acknowledges only the request it displayed. Unlike a
// panel, it keeps its identity when the focus action has been consumed.
func (a *App) consumeDocumentFocus(consumed, drawn uint64) {
	if consumed != 0 && consumed == drawn && consumed == a.readerFocus.Serial {
		a.readerFocus.Kind = ""
	}
}
