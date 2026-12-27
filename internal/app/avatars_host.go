package app

// Native mount. Supply the visible rows with author pictures and schedule missing addresses
// near the viewport.

import (
	"context"
	"path/filepath"
	"time"
	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"

	"xggit/internal/avatar"

	"xggit/internal/feature/avatars"
	"xggit/internal/gitread"
	"xggit/internal/viewui"
)

func (a *App) avatarLoader() *avatar.Loader {
	settings := a.prefs.Avatars()
	if a.avatars == nil {
		if !settings.Pictures() || a.closing || a.win == nil && a.uiPost == nil {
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
	a.avatars.Configure(avatar.Config{Source: settings.Known().Source, Directory: settings.Directory, CacheDirectory: cache})
	if !settings.Pictures() {
		return nil
	}
	return a.avatars
}

// avatarProjection only reads finished pictures.
func (a *App) avatarProjection(c *ui.Context, p *page) viewui.Avatars {
	settings := a.prefs.Avatars().Known()
	v := viewui.Avatars{Colors: avatars.Colors(c.Theme(), a.historyLaneColors(c)), Show: settings.Source != avatar.None, Round: settings.Shape == avatar.Circle}
	if loader := a.avatarLoader(); loader != nil {
		v.Images, v.Emails = loader.Images(p.avatars.Host()), p.avatars.Emails()
	}
	return v
}

// requestAvatars looks up authors near the reading position. Summary rows have
// no address, so one commit per unknown author is read first.
func (a *App) requestAvatars(p *page) {
	loader, job := a.avatarLoader(), &p.avatarJob
	if loader == nil || p.repo == nil {
		if job.Busy {
			job.Stop()
			p.avatars = p.avatars.Stopped()
		}
		return
	}
	if location := p.repo.Location(); p.avatars.Location() != location {
		if job.Cancel != nil {
			job.SignalCancel()
		}
		p.avatars = p.avatars.At(location)
		job.Reset()
	}
	start := max(0, min(captureReading(p).History.Row, p.timeline.Visible()))
	commits := func(yield func(*gitread.Commit) bool) {
		for i := start; i < min(p.timeline.Visible(), start+avatars.Rows); i++ {
			co := p.timeline.Table().Metadata(i)
			if !yield(&co) {
				return
			}
		}
	}
	next, people, lookup, begin := p.avatars.Next(time.Now(), commits, job.Busy)
	p.avatars = next
	for _, person := range people {
		loader.Request(person)
	}
	if !begin {
		return
	}
	repo := p.repo
	a.taskRepo(job, repo, "history-avatars", func(ctx context.Context) (func(), error) {
		answer, err := lookup.Run(ctx, repo)
		return func() {
			if p.repo == repo {
				p.avatars = p.avatars.With(answer)
			}
		}, err
	})
}

func (a *App) stopAvatars() {
	if a.avatars != nil {
		a.avatars.Close()
	}
}

func (p *page) stopAvatarRead()               { p.avatarJob.Stop() }
func (p *page) avatarReadSlot() *cmdexec.Slot { return &p.avatarJob }
