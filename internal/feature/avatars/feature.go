package avatars

import "xggit/internal/feature"

// Feature observes visible authors. Changes to the display preferences belong
// to settings. There is no command or workspace payload for an author lookup.
func Feature() feature.Feature[feature.Host] {
	return feature.Feature[feature.Host]{
		Name: "avatars",
		States: []feature.StateContract{{
			ID: "avatar-display", Owners: []string{"page", "current-run"},
			Fields:      []string{"layout.avatarSource", "layout.avatarShape"},
			Default:     "页面尚未读取作者地址，按当前设置显示头像或首字",
			Save:        "来源与形状由设置保存，页面不保存作者邮箱、图片或读取进度",
			SaveFailure: "读取失败保留已有图片，缺少的图片按原间隔重试",
			Restore:     "换仓库清空对应的作者索引，重启后按可见行重新查询，不重放旧请求",
		}},
	}
}
