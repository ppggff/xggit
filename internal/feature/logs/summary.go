package logs

import (
	"strconv"
	"time"

	"xggit/internal/diagnostic"
)

// Summary is the answer of ui.state about the logs. It names records and never
// holds their output.
type Summary struct {
	Watching          bool                  `json:"watching"`
	ReadCancelToken   string                `json:"readCancelToken"`
	ExportCancelToken string                `json:"exportCancelToken"`
	Snapshot          Reading               `json:"snapshot"`
	Token             string                `json:"token"`
	Open              bool                  `json:"open"`
	Source            string                `json:"source"`
	Kind              string                `json:"kind"`
	Result            string                `json:"result"`
	Level             string                `json:"level"`
	Query             string                `json:"query"`
	Repository        string                `json:"repository"`
	Operation         string                `json:"operation"`
	Action            string                `json:"action"`
	Task              string                `json:"task"`
	FromOperations    bool                  `json:"fromOperations"`
	Follow            bool                  `json:"follow"`
	Following         bool                  `json:"following"`
	Loading           bool                  `json:"loading"`
	Exporting         bool                  `json:"exporting"`
	Error             string                `json:"error,omitempty"`
	Retained          int                   `json:"retainedCount"`
	Visible           int                   `json:"visibleCount"`
	Limit             int                   `json:"visibleLimit"`
	Records           []Record              `json:"records"`
	Detail            Detail                `json:"detail"`
	Policy            diagnostic.Config     `json:"policy"`
	Storage           diagnostic.DiskStatus `json:"storage"`
}

// Reading says what the console has read, even while it reads again.
type Reading struct {
	StoreRun string `json:"storeRun"`
	Version  uint64 `json:"version"`
	Complete bool   `json:"complete"`
	Captured string `json:"captured"`
}

type Record struct {
	Key        string `json:"key"`
	Parent     string `json:"parent,omitempty"`
	Repository string `json:"repository"`
	Kind       string `json:"kind"`
	Operation  string `json:"operation"`
	Action     string `json:"action,omitempty"`
	Level      string `json:"level"`
	Result     string `json:"result"`
	HasDetail  bool   `json:"hasDetail"`
}

type Detail struct {
	Open      bool   `json:"open"`
	Key       string `json:"key,omitempty"`
	Loaded    bool   `json:"loaded"`
	HasDetail bool   `json:"hasDetail"`
	Section   string `json:"section"`
	Wrap      bool   `json:"wrap"`
	Find      Find   `json:"find"`
}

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

func (l *Engine) Summary(h Host) Summary {
	c, store, read := l.Console(), h.Store(), &l.content
	v := Summary{
		Watching: l.watching(h, l.watch), ReadCancelToken: l.CancelToken(h, "read"), ExportCancelToken: l.CancelToken(h, "export"),
		Snapshot: Reading{StoreRun: read.run, Version: read.version, Complete: read.complete},
		Token:    l.Token(h.Run()), Open: c.Open, Source: c.Source, Kind: c.Kind, Result: c.Result, Level: c.Level, Query: c.Query, Repository: c.Repository, Operation: c.Operation, Action: c.Action, Task: c.Task,
		FromOperations: c.FromOperations, Follow: c.Follow, Following: c.Follow, Loading: l.task.Busy || l.follow.Busy, Exporting: Exporting(h), Error: read.failure,
		Retained: len(read.entries), Limit: diagnostic.ArchiveCapacity, Records: []Record{}, Policy: store.Config(), Storage: store.Status(),
	}
	if !read.captured.IsZero() {
		v.Snapshot.Captured = read.captured.Format(time.RFC3339Nano)
	}
	if l.drawn {
		v.Following = l.reading().Position.Following
	}
	shown := l.shown()
	v.Visible = len(shown)
	for _, e := range shown {
		v.Records = append(v.Records, Record{Key: Key(e), Parent: joinKey(e.Run, e.Parent), Repository: repositoryKey(e), Kind: e.Kind, Operation: e.Operation, Action: e.ActionID, Level: diagnostic.Level(e), Result: e.Result, HasDetail: e.Detail != nil})
	}
	v.Detail = Detail{Open: c.Detail.Open, Key: c.Detail.Key, Loaded: c.Detail.Loaded, HasDetail: c.Detail.HasOutput, Section: c.Detail.Section, Wrap: c.Detail.Wrap}
	reading, text := l.State.reading(l.State.section()), l.record.texts[l.State.section()]
	if text != nil {
		reading = l.textReading(l.State.section())
	}
	v.Detail.Find = Find{Open: reading.FindOpen, Query: reading.Find, CaseSensitive: reading.CaseSensitive, WholeWord: reading.WholeWord, Regexp: reading.Regex, InSelection: reading.InSelection}
	if text != nil && reading.FindOpen {
		found := text.View(reading)
		v.Detail.Find.Matches, v.Detail.Find.Current, v.Detail.Find.Error = found.Matches, found.Current, found.FindError
	}
	return v
}

// FormValues are what the form of a command starts with.
func (l *Engine) FormValues(h Host, command string) map[string]string {
	c, task := l.Console(), "read"
	if command == cancelCommand {
		if Exporting(h) {
			task = "export"
		}
	} else {
		task = c.Detail.Key
	}
	v := map[string]string{
		"query": c.Query, "source": c.Source, "kind": c.Kind, "result": c.Result, "level": c.Level, "repository": c.Repository, "operation": c.Operation, "task": c.Task, "action": c.Action,
		"section": c.Detail.Section, "target": task, "direction": "next", "scope": "filtered", "mode": "expired", "enabled": strconv.FormatBool(c.Follow),
	}
	switch command {
	case "diagnostics.wrap":
		v["enabled"] = strconv.FormatBool(c.Detail.Wrap)
	case "diagnostics.find":
		f := l.textReading(l.State.section())
		v["query"], v["caseSensitive"], v["wholeWord"] = f.Find, strconv.FormatBool(f.CaseSensitive), strconv.FormatBool(f.WholeWord)
		v["regexp"], v["inSelection"] = strconv.FormatBool(f.Regex), strconv.FormatBool(f.InSelection)
	}
	return v
}

// Suggestions are values of the shown records for one field of a form.
func (l *Engine) Suggestions(command, field string) []string {
	out := []string{}
	seen := map[string]bool{"": true}
	for _, e := range l.shown() {
		v := ""
		switch task := e.Kind == "app"; {
		case field == "target" && (command == "diagnostics.select" || command == "diagnostics.task" && task), field == "task" && task:
			v = Key(e)
		case field == "repository":
			v = repositoryKey(e)
		case field == "operation" && task:
			v = e.Operation
		case field == "action":
			v = e.ActionID
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
