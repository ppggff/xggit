package app

import (
	"context"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/avatar"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/settingsview"
	"xggit/internal/viewui"
)

const (
	avatarRounded = "rounded"
	avatarCircle  = "circle"
	avatarRows    = 60
)

func normalizeAvatarSource(value string) string {
	if slices.Contains(avatar.Sources(), value) {
		return value
	}
	return avatar.Letters
}

func normalizeAvatarShape(value string) string {
	if value == avatarCircle {
		return value
	}
	return avatarRounded
}

func avatarDirectoryValid(d readingPrefs) bool {
	return d.AvatarSource != avatar.Local || d.AvatarDirectory == "" || filepath.IsAbs(d.AvatarDirectory)
}

func (a *App) avatarSettings(d readingPrefs, t func(string) string, menu func(name, label, value, caption string, options []settingsview.Choice, fill bool) int, text func(name, label, key, value, caption string) int, field func(int) *settingsview.Field) {
	choices := func(selected string, items ...[2]string) ([]settingsview.Choice, string) {
		var options []settingsview.Choice
		label := ""
		for _, item := range items {
			options = append(options, settingsview.Choice{Value: item[0], Label: t(item[1])})
			if item[0] == selected {
				label = t(item[1])
			}
		}
		return options, label
	}
	source := normalizeAvatarSource(d.AvatarSource)
	options, label := choices(source, [2]string{avatar.None, "不显示"}, [2]string{avatar.Letters, "姓名缩写"}, [2]string{avatar.Local, "本地图片"}, [2]string{avatar.Gravatar, "Gravatar"}, [2]string{avatar.Platform, "代码托管平台"})
	i := menu("avatarSource", "作者头像", source, label, options, false)
	field(i).Tooltip = t("Gravatar 会收到作者邮箱的哈希；代码托管平台会收到作者邮箱。其他选项不联网")
	shape := normalizeAvatarShape(d.AvatarShape)
	options, label = choices(shape, [2]string{avatarRounded, "圆角方形"}, [2]string{avatarCircle, "圆形"})
	if source == avatar.None {
		for j := range options {
			options[j].Disabled = true
		}
	}
	i = menu("avatarShape", "头像形状", shape, label, options, false)
	field(i).Inline, field(i).AccessibleLabel = true, t("头像形状")+" · "+label
	i = text("avatarDirectory", "头像文件夹", "settings/avatar-directory", d.AvatarDirectory, "头像文件夹")
	field(i).Placeholder = t("文件夹的绝对路径")
	field(i).Tooltip = t("图片以作者邮箱或邮箱 @ 前的部分命名，例如 ann@example.com.png")
	field(i).Hidden = source != avatar.Local
	if field(i).Invalid = !avatarDirectoryValid(d); field(i).Invalid {
		field(i).Tooltip = t("请填写头像文件夹的绝对路径")
	}
}

func (a *App) avatarLoader() *avatar.Loader {
	source := normalizeAvatarSource(a.prefs.AvatarSource)
	remote := source == avatar.Local || source == avatar.Gravatar || source == avatar.Platform
	if a.avatars == nil {
		if !remote || a.closing || a.win == nil && a.uiPost == nil {
			return nil
		}
		post := a.uiPost
		if post == nil {
			post = a.win.Update
		}
		a.avatars = avatar.New(post)
	}
	cache := ""
	if path := prefPath(); path != "" {
		cache = filepath.Join(filepath.Dir(path), "avatars")
	}
	a.avatars.Configure(avatar.Config{Source: source, Directory: a.prefs.AvatarDirectory, CacheDirectory: cache})
	if !remote {
		return nil
	}
	return a.avatars
}

// avatarColors tints the theme background with each graph color. The letter
// moves from that color toward black or white until it is readable.
func avatarColors(theme *ui.Theme, palette historyLanePalette) (out [5]viewui.AvatarColor) {
	mix := func(from, to ui.Color, share float32) ui.Color {
		part := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*share + .5) }
		return ui.Color{R: part(from.R, to.R), G: part(from.G, to.G), B: part(from.B, to.B), A: 255}
	}
	for i, color := range palette {
		background := mix(theme.Background, color, .24)
		ink := ui.Hex("#000000")
		if white := ui.Hex("#ffffff"); themeContrast(white, background) > themeContrast(ink, background) {
			ink = white
		}
		text := color
		for share := float32(.1); themeContrast(text, background) < 4.5 && share < 1.05; share += .1 {
			text = mix(color, ink, min(share, 1))
		}
		out[i] = viewui.AvatarColor{Text: text, Background: background}
	}
	return out
}

// avatarProjection only reads finished pictures.
func (a *App) avatarProjection(c *ui.Context, p *page) viewui.Avatars {
	v := viewui.Avatars{Colors: avatarColors(c.Theme(), a.historyLaneColors(c)), Show: normalizeAvatarSource(a.prefs.AvatarSource) != avatar.None, Round: a.prefs.AvatarShape == avatarCircle}
	if loader := a.avatarLoader(); loader != nil {
		v.Images, v.Emails = loader.Images(p.avatars.host), p.avatars.emails
	}
	return v
}

// pageAvatars is rebuilt from Git and never saved.
type pageAvatars struct {
	job    cmdexec.Slot
	key    string
	ready  bool
	host   string
	emails map[string]string
	asked  map[string]time.Time
	retry  time.Time
}

// requestAvatars looks up authors near the reading position. Summary rows have
// no address, so one commit per unknown author is read first.
func (a *App) requestAvatars(p *page) {
	loader := a.avatarLoader()
	v := &p.avatars
	if loader == nil || p.repo == nil {
		if v.job.Busy {
			v.job.Stop()
			clear(v.asked)
			v.retry = time.Time{}
		}
		return
	}
	now := time.Now()
	if key := p.repo.Location(); v.key != key {
		if v.job.Cancel != nil {
			v.job.Cancel()
		}
		*v = pageAvatars{key: key, emails: map[string]string{}, asked: map[string]time.Time{}, job: cmdexec.Slot{Seq: v.job.Seq}}
	}
	start := max(0, min(captureReading(p).History.Row, len(p.graph.Rows)))
	var unknown []string
	for _, row := range p.graph.Rows[start:min(len(p.graph.Rows), start+avatarRows)] {
		email, known := row.Commit.Identity().Email, true
		if email == "" {
			email, known = v.emails[row.Commit.Author]
		}
		if known {
			if v.ready {
				loader.Request(avatar.Person{Email: email, Host: v.host})
			}
			continue
		}
		if now.After(v.asked[row.Commit.Author]) && row.Commit.OID != "" && !v.job.Busy {
			v.asked[row.Commit.Author] = now.Add(avatar.RetryAfter)
			unknown = append(unknown, row.Commit.OID)
		}
	}
	if v.job.Busy || len(unknown) == 0 && (v.ready || now.Before(v.retry)) {
		return
	}
	v.retry = now.Add(avatar.RetryAfter)
	repo, ready := p.repo, v.ready
	a.taskRepo(&v.job, repo, "history-avatars", func(ctx context.Context) (func(), error) {
		var commits []gitread.Commit
		var err error
		if len(unknown) > 0 {
			commits, err = repo.CommitObjects(ctx, unknown)
		}
		host := ""
		if !ready {
			for _, remote := range repo.RemoteURLs(ctx) {
				if host = avatar.HostOf(remote); host != "" {
					break
				}
			}
		}
		return func() {
			if p.repo != repo {
				return
			}
			if !ready {
				v.ready, v.host = true, host
			}
			emails := make(map[string]string, len(v.emails)+len(commits))
			for name, email := range v.emails {
				emails[name] = email
			}
			for _, commit := range commits {
				emails[commit.Author] = commit.Identity().Email
			}
			v.emails = emails
		}, err
	})
}

func (a *App) stopAvatars() {
	if a.avatars != nil {
		a.avatars.Close()
	}
}
