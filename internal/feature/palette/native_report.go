package palette

import (
	"encoding/json"
	"fmt"
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/commandview"
	"xggit/internal/stdreader"
)

func InputKeys(library bool, v *commandview.Values, body *commandview.Body) map[string]bool {
	keys := map[string]bool{}
	if library {
		keys["command-library/query"] = true
	} else {
		for _, field := range v.Panel.Fields {
			keys["commands/argument/"+field.Name] = true
		}
	}
	if body.Loaded {
		keys[body.FindKey], keys[body.GoToKey] = true, true
	}
	return keys
}

func ChangedFolds(before, after [][2]int) (string, bool) {
	if reflect.DeepEqual(before, after) {
		return "", false
	}
	if after == nil {
		after = [][2]int{}
	}
	raw, _ := json.Marshal(after)
	return string(raw), true
}

// SourceFields binds the accepted reading and the text to one editor input.
func SourceFields(identity, text string, observed stdreader.ReadingState) ([]cmdexec.FormField, error) {
	reading, err := json.Marshal(SourceReading{Identity: identity, Reading: observed})
	if err != nil {
		return nil, err
	}
	return []cmdexec.FormField{{Name: "source", Value: text}, {Name: "reading", Value: string(reading)}}, nil
}

func SourceResult(result cmdexec.Result) error {
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	if result.Status != "completed" {
		return fmt.Errorf("定义输入未完成发布")
	}
	return nil
}
