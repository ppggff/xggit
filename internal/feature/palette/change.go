package palette

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/commanddefs"
	"xggit/internal/readingcontrol"
)

// Change carries a prepared value transformation and the effects observed
// at that boundary. No external store or editor is mutated by preparation.
type Change struct {
	before, after                         cmdkernel.Target
	kind                                  string
	changed, definition                   bool
	edit                                  func(*Book, *Library, string)
	panel                                 func(State) State
	write                                 *replacement
	update, remove                        string
	find, bind, open, operation           bool
	libraryToken, outputToken, readingKey string
	output                                *readingcontrol.Text
}

type replacement struct {
	key     string
	records []json.RawMessage
}

func (v *Change) Effect() (cmdkernel.Target, cmdkernel.Target, string, bool) {
	return v.before, v.after, v.kind, v.changed
}

type WindowOpening struct {
	Panel           string
	Dismiss         []string
	Operation, Form bool
}

func (v *Change) Opening(operationsVisible bool) WindowOpening {
	if !v.open {
		return WindowOpening{}
	}
	o := WindowOpening{Panel: "commands", Dismiss: []string{"command-library", "catalog"}, Operation: v.operation, Form: v.kind != ""}
	if v.operation && operationsVisible {
		o.Dismiss = append(o.Dismiss, "operations")
	}
	return o
}

// Presentation is a description of accepted component changes. No native
// references or callbacks are retained by the palette.
type Presentation struct {
	Output         *readingcontrol.Text
	update, remove string
	bind, find     bool
}

func (v *Change) Native() Presentation {
	return Presentation{Output: v.output, update: v.update, remove: v.remove, bind: v.bind, find: v.find}
}

type Mounts struct {
	BindPage, ShowOutput func()
	Remove, Update, Find func(id string)
}

func (p Presentation) Place(m Mounts) {
	if p.bind {
		m.BindPage()
	}
	if p.Output != nil {
		m.ShowOutput()
	}
	if p.remove != "" {
		m.Remove(p.remove)
	}
	if p.update != "" {
		m.Update(p.update)
	}
	if p.find {
		m.Find(p.update)
	}
}

func (v *Change) Check(w Window, closing bool) error {
	if v.libraryToken != "" && w.LibraryToken() != v.libraryToken {
		return fmt.Errorf("原命令库目标已变化")
	}
	if v.outputToken != "" && (closing || w.OutputToken() != v.outputToken || cmdkernel.Key(ReadingValue(w.Panel.outputReading)) != v.readingKey) {
		return fmt.Errorf("命令结果已变化，请重新查询")
	}
	return nil
}
func (v *Change) Writes() bool { return v.write != nil }
func (v *Change) Persist(store *commanddefs.Store) (string, error) {
	if v.write == nil {
		return "", nil
	}
	if store == nil {
		return "", fmt.Errorf("用户定义存储不可用，草稿已保留")
	}
	if err := store.Replace(v.write.key, v.write.records); err != nil {
		return "", err
	}
	_, key := store.Snapshot()
	return key, nil
}
func (v *Change) Apply(book Book, library Library, panel State, key string) (Book, Library, State) {
	if !v.changed {
		return book, library, panel
	}
	if v.edit != nil {
		v.edit(&book, &library, key)
	}
	if v.definition {
		book.revision++
	}
	if v.panel != nil {
		panel = v.panel(panel)
	}
	return book, library, panel
}

func (v *Change) Guarded() bool { return v.libraryToken != "" || v.outputToken != "" }
