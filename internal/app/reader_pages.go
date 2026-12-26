package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/body"
	"xggit/internal/filebodyview"
)

// Reader coordinates the four kinds of mounted text with the shared commands.
// Only preparation takes a native reading. Publication checks the mount again.
func (h *bodyHost) Reader(r body.ReaderRequest, capture bool) (body.Reader, error) {
	a := h.a
	args := cmdexec.Args{Scope: r.Scope, Source: r.Source, Target: r.Target, ProjectionToken: r.ProjectionToken, Repository: r.Repository, Page: r.Page}
	if capture {
		var err error
		switch r.Scope {
		case "page":
			if a.workspaceModalOpen() {
				return body.Reader{}, fmt.Errorf("请先关闭当前面板")
			}
			err = a.capturePageBodyReading(args)
		case "diagnostic":
			err = a.logs.CaptureText()
		case "definition", "command-output":
			err = a.captureCommandNativeReading(r.Scope)
		}
		if err != nil {
			return body.Reader{}, err
		}
	}
	m, err := a.readerMount(args)
	if err != nil {
		return body.Reader{}, err
	}
	r.Source, r.Repository, r.Page = m.args.Source, m.args.Repository, m.args.Page
	v := body.Reader{Address: r, Identity: m.identity, File: m.file, Text: m.text, Reading: m.reading}
	if m.file != nil {
		v.Guard = a.liveOpenPageGuard(m.owner, m.page)
		if capture {
			v.Guard = a.historyOwnerGuard(m.owner, m.page)
		}
		v.Pose = m.page.fileBodyReadingValue()
		v.Options = a.fileBodyDiffOptions(m.page)
	}
	if !capture {
		h.mounted = m
	}
	return v, nil
}

func (h *bodyHost) InstallReader(r body.ReaderRequest, u body.ReaderUpdate) {
	a, m := h.a, h.mounted
	switch r.Scope {
	case "page":
		p := m.page
		p.fileBody = p.fileBody.WithReading(u.Pose)
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		if u.Reveal {
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
		if u.FocusText {
			u.Focus = "body"
		}
	case "diagnostic":
		a.logs.State = a.logs.State.WithReaderCommand(u.Reading, u.Reveal, u.FocusText)
	case "definition":
		d := a.commands.definitions.drafts[m.args.Source]
		d.Reading = cloneCommandReading(&u.Reading)
		d.readerEpoch++
		d.bodyReveal = u.Reveal
		if u.FocusText {
			d.bodyFocusSerial++
		}
	case "command-output":
		a.commands.panel.outputReading = cloneCommandReading(&u.Reading)
		a.commands.panel.readingVersion++
		a.commands.panel.bodyReveal = u.Reveal
		if u.FocusText {
			a.commands.panel.bodyFocusSerial++
		}
	}
	if u.Focus != "" {
		a.readerFocus = readerFocusRequest{Token: m.identity, Kind: u.Focus, Serial: a.readerFocus.Serial + 1}
	}
	h.mounted = nil
}
