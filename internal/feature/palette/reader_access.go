package palette

import (
	"fmt"

	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

// DefinitionReader requires the exact editor that was selected and
// installed. The caller still has to verify the lifetime of its text.
func DefinitionReader(visible bool, editing, selected, source string, exists bool) error {
	if !visible || editing != source || selected != source || !exists {
		return fmt.Errorf("请先打开此定义的编辑器")
	}
	return nil
}
func OutputReader(visible, installed bool) error {
	if !visible || !installed {
		return fmt.Errorf("请先打开命令结果")
	}
	return nil
}

// ReaderAccess is a detached description. The editor and the live
// document still belong to the window.
type ReaderAccess struct {
	Draft   *Draft
	Source  string
	Reading stdreader.ReadingState
}

func ResolveReader(scope, source string, panel State, library Library, book Book, output bool) (ReaderAccess, error) {
	switch scope {
	case "definition":
		if err := DefinitionReader(library.Open(), book.Editing(), library.Selected(), source, book.HasDraft(source)); err != nil {
			return ReaderAccess{}, err
		}
		d := book.Draft(source)
		return ReaderAccess{Source: source, Draft: d, Reading: ReadingValue(d.Reading)}, nil
	case "command-output":
		if err := OutputReader(panel.Open(), output); err != nil {
			return ReaderAccess{}, err
		}
		return ReaderAccess{Source: panel.ID(), Reading: ReadingValue(panel.outputReading)}, nil
	default:
		return ReaderAccess{}, fmt.Errorf("未知阅读区域")
	}
}

// LiveBodies keeps mounted editors even while another definition is in
// front. Output has its own lifetime and is never a definition.
func LiveBodies[T any](run string, library bool, b Book, definitions map[string]*T, output *T, inspect func(*T) (string, bool)) []string {
	if !library {
		if output == nil {
			return nil
		}
		lifetime, _ := inspect(output)
		return []string{readingcontrol.TextLifetime(run, "command-output", lifetime)}
	}
	var live []string
	for id, editor := range definitions {
		if editor == nil || !b.HasDraft(id) {
			continue
		}
		if lifetime, loaded := inspect(editor); loaded {
			live = append(live, readingcontrol.TextLifetime(run, "definition", lifetime))
		}
	}
	return live
}
