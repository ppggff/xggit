package settings

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"
)

// The arguments of the commands that save a setting at once.
type (
	Motion struct {
		Enabled *bool  `json:"enabled"`
		Token   string `json:"projectionToken,omitempty"`
	}
	Slots struct {
		Count string `json:"count"`
		Token string `json:"projectionToken,omitempty"`
	}
	Zoom struct {
		Direction string `json:"direction"`
	}
)

// slotCounts are how many shortcuts the title bar can show.
var slotCounts = titlebar.SlotCounts()

var TitlebarFact = cmdkernel.NewFact[titlebar.Configuration](80, "titlebar")

// TitlebarToken identifies the title bar that a caller has seen.
func TitlebarToken(h Host) string {
	return "titlebar:" + h.Run() + ":" + cmdkernel.Key(h.Store().Values().Titlebar())
}

const barSaved = "titlebar.settings.saved"

// bar changes how the title bar is set up.
type bar struct {
	key           string
	before, after titlebar.Configuration
}

func prepareMotion(h Host, args Motion) (feature.Intent[Host], error) {
	return configure(h, args.Token, func(before titlebar.Configuration) (titlebar.Configuration, error) {
		if args.Enabled == nil {
			return before, errors.New("请提供动画开关")
		}
		return titlebar.Configure(before, titlebar.Change{SetMotion: true, Motion: *args.Enabled})
	})
}

func prepareSlots(h Host, args Slots) (feature.Intent[Host], error) {
	return configure(h, args.Token, func(before titlebar.Configuration) (titlebar.Configuration, error) {
		n, err := strconv.Atoi(args.Count)
		if err != nil {
			return before, titlebar.InvalidSlotCount()
		}
		return titlebar.Configure(before, titlebar.Change{SetSlots: true, Slots: n})
	})
}

func configure(h Host, token string, edit func(titlebar.Configuration) (titlebar.Configuration, error)) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, errors.New("标题栏设置命令不可用")
	}
	if token != "" && token != TitlebarToken(h) {
		return nil, errors.New("标题栏设置已变化，请重新查询")
	}
	before := h.Store().Values().Titlebar()
	after, err := edit(before)
	if err != nil {
		return nil, err
	}
	return &bar{key: h.Store().Key(), before: before, after: after}, nil
}

func (v *bar) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.target(v.after)}, nil
}

func (v *bar) target(c titlebar.Configuration) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{TitlebarFact.Of(&c)}}
}

func (v *bar) Apply(h Host, e *cmdexec.Execution) error {
	answer := h.Answer(e)
	if !e.Kernel.CheckContext() || h.Store().Key() != v.key {
		return errors.New("缺少有效的正式标题栏设置合同")
	}
	answer.Report(v.before)
	if v.before == v.after {
		return nil
	}
	if err := e.Kernel.RequireEffects(barSaved); err != nil {
		return err
	}
	install, err := h.Store().Save(h.Store().Values().WithTitlebar(v.after))
	if err != nil {
		answer.Fail("settings_save_failed", fmt.Sprintf("保存设置失败：%s", err))
		return err
	}
	return answer.Commit([]cmdkernel.Effect{{Kind: barSaved, Before: v.target(v.before), After: v.target(v.after)}}, func() {
		install()
		answer.Report(v.after)
	})
}

const zoomSaved = "settings.interface.zoom.saved"

type zoom struct{ before, after int }

func prepareZoom(h Host, args Zoom) (feature.Intent[Host], error) {
	before := preferences.Zoom(h.Store().Values().InterfaceZoom)
	at, last := slices.Index(preferences.Zooms, before), len(preferences.Zooms)-1
	switch args.Direction {
	case "in":
		return &zoom{before, preferences.Zooms[min(at+1, last)]}, nil
	case "out":
		return &zoom{before, preferences.Zooms[max(at-1, 0)]}, nil
	case "reset":
		return &zoom{before, 100}, nil
	}
	return nil, errors.New("无效的界面缩放操作")
}

func (v *zoom) Start(Host) (feature.Start, error) {
	return feature.Start{Target: cmdkernel.Target{Facts: facts(zoomed(v.after))}}, nil
}

func zoomed(percent int) feature.PanelSummary {
	return feature.PanelSummary{Panel: "interface-zoom", Key: strconv.Itoa(percent)}
}

func (v *zoom) Apply(h Host, e *cmdexec.Execution) error {
	if err := e.Kernel.RequireEffects(zoomSaved); err != nil {
		return err
	}
	values := h.Store().Values()
	if h.Closing() || preferences.Zoom(values.InterfaceZoom) != v.before {
		return errors.New("界面缩放已变化，请重试")
	}
	if v.before == v.after {
		return nil
	}
	values.InterfaceZoom = v.after
	install, err := h.Store().Save(values)
	if err != nil {
		return err
	}
	return h.Answer(e).Commit(applied(zoomSaved, zoomed(v.before), zoomed(v.after)), install)
}
