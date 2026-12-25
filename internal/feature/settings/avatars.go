package settings

import (
	"xggit/internal/avatar"
	"xggit/internal/settingsview"
)

// avatarFields are the rows for the pictures beside authors.
func avatarFields(s avatar.Settings, text func(string) string) []settingsview.Field {
	menu := func(name, label, value string, items ...[2]string) settingsview.Field {
		f := settingsview.Field{Name: name, Label: text(label), Value: value, Kind: settingsview.Menu}
		for _, item := range items {
			f.Options = append(f.Options, settingsview.Choice{Value: item[0], Label: text(item[1])})
			if item[0] == value {
				f.Caption = text(item[1])
			}
		}
		return f
	}
	known := s.Known()
	source := menu("avatarSource", "作者头像", known.Source, [2]string{avatar.None, "不显示"}, [2]string{avatar.Letters, "姓名缩写"}, [2]string{avatar.Local, "本地图片"}, [2]string{avatar.Gravatar, "Gravatar"}, [2]string{avatar.Platform, "代码托管平台"})
	source.Tooltip = text("Gravatar 会收到作者邮箱的哈希；代码托管平台会收到作者邮箱。其他选项不联网")
	shape := menu("avatarShape", "头像形状", known.Shape, [2]string{avatar.Rounded, "圆角方形"}, [2]string{avatar.Circle, "圆形"})
	for i := range shape.Options {
		shape.Options[i].Disabled = known.Source == avatar.None
	}
	shape.Inline, shape.AccessibleLabel = true, text("头像形状")+" · "+shape.Caption
	directory := settingsview.Field{Name: "avatarDirectory", Label: text("头像文件夹"), Value: s.Directory, Caption: text("头像文件夹"), Kind: settingsview.Text,
		InputKey: "settings/avatar-directory", Placeholder: text("文件夹的绝对路径"), Tooltip: text("图片以作者邮箱或邮箱 @ 前的部分命名，例如 ann@example.com.png"),
		Hidden: known.Source != avatar.Local, Invalid: !s.DirectoryValid()}
	if directory.Invalid {
		directory.Tooltip = text("请填写头像文件夹的绝对路径")
	}
	return []settingsview.Field{source, shape, directory}
}
