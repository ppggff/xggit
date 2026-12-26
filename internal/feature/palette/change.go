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
func (v *Change) Opening() (open, operation bool) { return v.open, v.operation }
func (v *Change) BindPage() bool                  { return v.bind }
func (v *Change) Native() (update, remove string, find bool, output *readingcontrol.Text) {
	return v.update, v.remove, v.find, v.output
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
