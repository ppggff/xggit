package settings

import (
	"testing"

	"xggit/internal/avatar"
)

func TestFieldsShowTheFolderForLocalPictures(t *testing.T) {
	text := func(s string) string { return "<" + s + ">" }
	fields := avatarFields(avatar.Settings{Source: avatar.Local, Directory: "faces", Shape: avatar.Circle}, text)
	if len(fields) != 3 || fields[0].Name != "avatarSource" || fields[1].Name != "avatarShape" || fields[2].Name != "avatarDirectory" {
		t.Fatal(fields)
	}
	if f := fields[0]; f.Value != avatar.Local || f.Caption != "<本地图片>" || len(f.Options) != len(avatar.Sources()) {
		t.Fatal(f)
	}
	if f := fields[1]; f.AccessibleLabel != "<头像形状> · <圆形>" || f.Options[0].Disabled {
		t.Fatal(f)
	}
	if f := fields[2]; f.Hidden || !f.Invalid || f.Tooltip != "<请填写头像文件夹的绝对路径>" || f.InputKey != "settings/avatar-directory" {
		t.Fatal(f)
	}
	fields = avatarFields(avatar.Settings{Source: avatar.None, Directory: "faces"}, text)
	if !fields[1].Options[0].Disabled || !fields[1].Options[1].Disabled || !fields[2].Hidden || fields[2].Invalid {
		t.Fatal(fields)
	}
}
