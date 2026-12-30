// Package historyorder describes the traversal orders offered for commit
// history. Neither a command nor a saved request can supply a raw Git flag.
package historyorder

type Choice struct {
	Value, Label, Argument string
}

const Default = "date"

// Choices returns independent values in menu and command order.
func Choices() []Choice {
	return []Choice{
		{Default, "日期优先（保持父子顺序）", "--date-order"},
		{"topo", "拓扑分组（连续展示支线）", "--topo-order"},
	}
}

func Values() []string {
	choices := Choices()
	values := make([]string, len(choices))
	for i, order := range choices {
		values[i] = order.Value
	}
	return values
}

// Lookup is strict. Only readers of older pages may supply the default
// for a missing order. Stored recent targets must already be canonical.
func Lookup(value string) (Choice, bool) {
	for _, order := range Choices() {
		if order.Value == value {
			return order, true
		}
	}
	return Choice{}, false
}
