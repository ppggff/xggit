package logui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/logview"
)

func consoleFrame(values logview.Values, repository, level string) logview.Snapshot {
	values.Scene, values.Token, values.QueryLifetime, values.Open = "log", "v1", "life", true
	all := func(rest ...string) []logview.Choice {
		out := []logview.Choice{{Value: "", Label: "全部"}}
		for _, value := range rest {
			out = append(out, logview.Choice{Value: value, Label: value})
		}
		return out
	}
	field := func(name, title, value string, choices []logview.Choice) logview.FilterField {
		label := value
		if label == "" {
			label = "全部"
		}
		return logview.FilterField{Name: name, Value: value, Label: label, Accessible: title, Choices: choices}
	}
	filters := []logview.FilterField{
		field("source", "日志运行范围", "current", all("current")),
		field("repository", "日志仓库", repository, all(repository)),
		field("level", "显示级别", level, all(level)),
	}
	rows := []logview.Row{{Key: "1", Label: "row", Title: "读取文件", Level: "INFO", ID: "#1", Status: "已完成"}}
	labels := map[string]string{"筛选 · %d": "筛选 · %d", "%d 项条件": "%d 项条件"}
	return logview.New(values, logview.Detail{}, logview.Body{}, rows, filters, nil, labels)
}

func TestConsoleConditionsKeepTheTableInPlace(t *testing.T) {
	for _, width := range []int{520, 1000} {
		runtime := New()
		frame := consoleFrame(logview.Values{Status: "快照"}, "", "")
		var actions []Action
		tt := ui.NewTester(func(c *ui.Context) { actions = append(actions, runtime.Console(c, frame).Actions...) }, width, 500)
		tt.Frame()
		tt.Frame()
		before, ok := tt.Find("读取文件")
		if !ok || !tt.HasText("筛选") {
			t.Fatal(width, tt.Texts())
		}
		frame = consoleFrame(logview.Values{Status: "快照", Warning: "日志写盘不可用，保留内存记录", Association: "#12 @abcdef", Filtered: true}, "a-repository-with-a-long-name", "WARN")
		tt.Frame()
		tt.Frame()
		tt.Frame()
		after, _ := tt.Find("读取文件")
		if before.Y != after.Y {
			t.Fatal("conditions or the warning moved the table", width, before, after)
		}
		if !tt.HasText("筛选 · 2") {
			t.Fatal("filter count missing", tt.Texts())
		}
		if dir := os.Getenv("XGGIT_UI_ACCEPTANCE_DIR"); dir != "" {
			name := map[int]string{520: "log-narrow.png", 1000: "log-wide.png"}[width]
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
		actions = nil
		label := "移除筛选条件：显示级别 · WARN"
		if width < 740 {
			if err := tt.Click("3 项条件"); err != nil {
				t.Fatal("conditions did not merge", err, tt.Texts())
			}
			if err := tt.ChooseMenuItem(label); err != nil {
				t.Fatal(err)
			}
		} else if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		if len(actions) != 1 || actions[0].Kind != logview.Filter || actions[0].Name != "level" || actions[0].Value != "" {
			t.Fatal("condition did not clear through the filter action", width, actions)
		}
	}
}
