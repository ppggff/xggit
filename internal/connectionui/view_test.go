package connectionui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
	"xggit/internal/connectionview"
	"xggit/internal/viewui"
)

func TestCatalogLongLocationHintsPreserveRowsAndKeyboardSelection(t *testing.T) {
	r := New()
	value := "ssh://git@build-team-alpha-production-cluster-east.example:2222/"
	v := connectionview.Values{Section: "connections", Selected: "east", RowsToken: "rows"}
	rows := []connectionview.Row{{ID: "east", Name: "East", Detail: value}, {ID: "west", Name: "West", Detail: value + "west"}}
	r.frame = connectionview.New(v, nil, rows, nil, nil, nil, nil)
	tt := ui.NewTester(func(c *ui.Context) {
		viewui.ConfigureHover(c, "shift")
		ui.Column(c).Width(220).Height(200).Padding(20).Children(func() { r.catalogList(c) })
	}, 400, 240)
	tt.Frame()
	before, _ := tt.Find("East")
	tt.Move(before.X+10, before.Y+23)
	tt.Advance(time.Second)
	if !tt.HasText(value) {
		t.Fatal("pointer cannot read full location")
	}
	if after, _ := tt.Find("East"); after != before {
		t.Fatal("tooltip shifted rows")
	}
	tt.Move(390, 230)
	tt.Key(0, ui.KeyTab)
	if !tt.HasText("East\n" + value) {
		t.Fatal("focused list does not expose selected full value")
	}
	tt.Key(0, ui.KeyDown)
	if len(r.report.Actions) != 1 || r.report.Actions[0].Kind != connectionview.SelectRow || r.report.Actions[0].Value != "west" {
		t.Fatal("keyboard selection contract changed", r.report.Actions)
	}
}

func TestSSHMenuCannotApplyToReplacementDraft(t *testing.T) {
	runtime := New()
	v := connectionview.Values{Scene: "ssh:1", Open: true, DraftToken: "draft:1"}
	menu := connectionview.Menu{Kind: connectionview.ChooseSavedSSH, Key: "saved", Label: "Saved", AfterFields: true, Choices: []connectionview.Choice{{Value: "connection-1", Label: "Server"}}}
	frame := connectionview.New(v, nil, nil, nil, []connectionview.Menu{menu}, nil, nil)
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { r := runtime.SSH(c, frame); actions = append(actions, r.Actions...) }, 700, 600)
	if err := tt.Click("Saved"); err != nil {
		t.Fatal(err)
	}
	v.DraftToken = "draft:2"
	frame = connectionview.New(v, nil, nil, nil, []connectionview.Menu{menu}, nil, nil)
	tt.Frame()
	if err := tt.ChooseMenuItem("Server"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 0 {
		t.Fatal("old menu rewrote replacement draft", actions)
	}
	if err := tt.Click("Saved"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Server"); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].DraftToken != "draft:2" || actions[0].Value != "connection-1" {
		t.Fatal("new menu failed", actions)
	}
}

func TestSSHNativeProbeButtonEmitsIntent(t *testing.T) {
	r := New()
	frame := connectionview.New(connectionview.Values{Open: true, Scene: "ssh", DraftToken: "form"}, nil, nil, nil, nil, nil, nil)
	var actions []Action
	tt := ui.NewTester(func(c *ui.Context) { report := r.SSH(c, frame); actions = append(actions, report.Actions...) }, 700, 600)
	before, _ := tt.Find("测试连接")
	if err := tt.Click("测试连接"); err != nil {
		t.Fatal(err)
	}
	after, _ := tt.Find("测试连接")
	if before != after || len(actions) != 1 || actions[0].Kind != connectionview.ProbeSSH {
		t.Fatal("initial pointer input moved layout or lost probe", before, after, actions)
	}
}

func TestWelcomePendingClickCannotAdoptNewSourceOrStore(t *testing.T) {
	for _, replacement := range []string{"new-source-version", "new-store-instance"} {
		t.Run(replacement, func(t *testing.T) {
			r := New()
			v := connectionview.Values{Scene: "welcome", RowsToken: "original", Available: true}
			rows := []connectionview.Row{{ID: "same-entry", Name: "Repository"}}
			frame := connectionview.New(v, nil, rows, nil, nil, nil, nil)
			var actions []Action
			tt := ui.NewTester(func(c *ui.Context) { report := r.Welcome(c, frame); actions = append(actions, report.Actions...) }, 700, 600)
			bounds, _ := tt.Find("Repository")
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			v.RowsToken = replacement
			frame = connectionview.New(v, nil, rows, nil, nil, nil, nil)
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			if len(actions) != 0 {
				t.Fatal("old click adopted replacement", actions)
			}
			if err := tt.Click("Repository"); err != nil {
				t.Fatal(err)
			}
			if len(actions) != 1 || actions[0].Kind != connectionview.ActivateRow || actions[0].Value != "same-entry" {
				t.Fatal("fresh click failed", actions)
			}
		})
	}
}
