package historyorder

import (
	"slices"
	"testing"
)

func TestOrdersAreClosedAndDetached(t *testing.T) {
	want := []Choice{{"date", "日期优先（保持父子顺序）", "--date-order"}, {"topo", "拓扑分组（连续展示支线）", "--topo-order"}}
	choices, values := Choices(), Values()
	if !slices.Equal(choices, want) || len(values) != len(want) || values[0] != Default {
		t.Fatal(choices, values)
	}
	for i, c := range want {
		choices[i].Argument = "--reverse"
		values[i] = "other"
		if got, ok := Lookup(c.Value); !ok || got != c || Values()[i] != c.Value {
			t.Fatal("caller changed a shared declaration", c)
		}
	}
	for _, value := range []string{"", "unknown", "--date-order"} {
		if _, ok := Lookup(value); ok {
			t.Error("accepted noncanonical history order", value)
		}
	}
}
