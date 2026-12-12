// Package managementui renders the shared dialog and returns bounded UI intent.
package managementui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/settingsui"
	"xggit/internal/settingsview"
	"xggit/internal/viewui"
)

type Labels struct {
	Close, Settings, Catalog, Drafts, Grants                             string
	Restore, NoDrafts, Client, Create                                    string
	Active, NoGrants, GrantHint, Credential                              string
	AllRepos, Discard, Cancel, ConfirmDiscard, DraftPrompt               string
	SelectedScope, AllScope, Future, SaveScope, ConfirmScope, ConfirmAll string
	Enable, Disable, Disabled, Delete, DeletePrompt, ConfirmDelete       string
	CLINone, CLIRead, CLICollaborate                                     string
}

type DraftRow struct{ ID, Target, Origin, Title, Body, Preview, Updated, Version, RepoName, RepoLocation string }
type GrantRow struct {
	ID, Name, Mode, CLIAccess, Repositories, Version string
	Disabled                                         bool
}
type RepositoryRow struct{ ID, Name, Location string }
type Model struct {
	NoDraftHover                                          bool
	Section, Location, OwnerKey, Message, Secret, Problem string
	RepoFilter, SelectedClient                            string
	RestoreBusy                                           bool
	Labels                                                Labels
	Settings                                              settingsview.Snapshot
	Catalog                                               connectionview.Snapshot
	Drafts                                                []DraftRow
	Grants                                                []GrantRow
	Repositories                                          []RepositoryRow
}

type Report struct {
	Section, Draft, Discard, CreateGrant                     string
	Repository, Client, ClientAction, Mode, Scope, CLIAccess string
	Close, Escape, SelectRepository                          bool
	Settings                                                 settingsui.Report
	Catalog                                                  connectionui.Report
}

func Render(c *ui.Context, m Model, settings *settingsui.Runtime, connections *connectionui.Runtime) Report {
	var r Report
	c = c.Key("management")
	w, h := c.Size()
	if w <= 0 {
		w = 1000
	}
	if h <= 0 {
		h = 700
	}
	width, height := min(float32(940), max(260, w-48)), min(float32(500), max(180, h-62))
	// Keep the reading groups above the fixed footer, without changing
	// dialog height when switching settings categories.
	if m.Section == "settings" && w >= 910 {
		height = min(float32(580), max(float32(180), h-62))
	}
	sideWidth := min(float32(142), width*0.32)
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(width).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Height(height).Gap(10).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c.Key("management-sections")).Width(sideWidth).FillHeight().Shrink(0).Gap(4).Padding(5, 6).Justify(ui.Start).Children(func() {
					for _, item := range []struct{ id, title string }{{"settings", m.Labels.Settings}, {"catalog", m.Labels.Catalog}, {"drafts", m.Labels.Drafts}, {"grants", m.Labels.Grants}} {
						key := c.Key(item.id)
						button := ui.ButtonBase(key).Role(ui.RoleButton).Label(item.title).FillWidth().Height(28).Padding(4, 8).Radius(4).Justify(ui.Start)
						button.Children(func() { ui.Text(key, item.title).SingleLine().Ellipsis("…").FillWidth() })
						if item.id == m.Section {
							button.Background(c.Theme().Selection)
						}
						if button.Clicked() && item.id != m.Section {
							r.Section = item.id
						}
					}
					ui.Box(c).Grow(1)
					if m.Section != "settings" && ui.Button(c.Key("close-management"), m.Labels.Close).FillWidth().Clicked() {
						r.Close = true
					}
				})
				ui.Box(c).Width(1).FillHeight().Background(c.Theme().Border)
				ui.Column(c.Key(m.Section)).Grow(1).MinWidth(0).FillHeight().Padding(0, 4, 0, 2).Gap(8).Justify(ui.Start).Children(func() {
					switch m.Section {
					case "settings":
						r.Settings = settings.Content(c, m.Settings, height)
						r.Close = r.Settings.CloseManagement
					case "catalog":
						r.Catalog = connections.CatalogContent(c, m.Catalog, width-sideWidth-21, height)
					case "drafts", "grants":
						collaboration(c, m, &r)
					}
				})
			})
			if m.Problem != "" {
				ui.Text(c, m.Problem).FillWidth().TextColor(c.Theme().Danger)
			}
		})
	})
	r.Escape = !open
	return r
}

func collaboration(c *ui.Context, m Model, r *Report) {
	title := m.Labels.Drafts
	if m.Section == "grants" {
		title = m.Labels.Grants
	}
	viewui.PanelHeading(c).Children(func() { viewui.PanelTitle(c, title) })
	viewui.PanelDivider(c)
	if m.Location != "" {
		ui.Text(c, m.Location).SingleLine().Ellipsis("…").Tooltip(m.Location).
			FontSize(11).TextColor(c.Theme().TextMuted).FillWidth()
	}
	if m.Message != "" {
		ui.Text(c, m.Message).FillWidth()
		return
	}
	if m.Section == "drafts" {
		drafts(c, m, r)
	} else {
		grants(c.Key(m.OwnerKey), m, r)
	}
}

func drafts(c *ui.Context, m Model, r *Report) {
	ui.Row(c.Key("draft-page")).FillWidth().Grow(1).MinHeight(0).Gap(10).AlignItems(ui.Stretch).Children(func() {
		ui.Scroll(c.Key("repositories")).Width(142).MinWidth(82).Shrink(1).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Gap(3).Justify(ui.Start).Children(func() {
				if listButton(c.Key("all"), m.Labels.AllRepos, "", m.RepoFilter == "") {
					r.SelectRepository = true
				}
				for _, repo := range m.Repositories {
					if listButton(c.Key(repo.ID), repo.Name, repo.Location, m.RepoFilter == repo.ID) {
						r.SelectRepository, r.Repository = true, repo.ID
					}
				}
			})
		})
		ui.Box(c).Width(1).FillHeight().Background(c.Theme().Border)
		ui.Scroll(c.Key("saved-drafts")).Grow(1).MinWidth(0).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Justify(ui.Start).Children(func() {
				if len(m.Drafts) == 0 {
					ui.Text(c, m.Labels.NoDrafts).TextColor(c.Theme().TextMuted).Padding(8)
				}
				for _, d := range m.Drafts {
					draftRow(c.Key(d.ID), m, d, r)
				}
			})
		})
	})
}

func listButton(c *ui.Context, title, subtitle string, selected bool) bool {
	button := ui.ButtonBase(c).Role(ui.RoleButton).Label(title).Tooltip(subtitle).FillWidth().MinWidth(0).Padding(5, 9).Radius(4).Justify(ui.Start)
	if selected {
		button.Background(c.Theme().Selection)
	}
	button.Children(func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).Bold().FillWidth().SingleLine().Ellipsis("…")
			if subtitle != "" {
				viewui.MiddleText(c, subtitle, 11).TextColor(c.Theme().TextMuted)
			}
		})
	})
	return button.Clicked()
}

func draftRow(c *ui.Context, m Model, d DraftRow, r *Report) {
	confirm := ui.Local(c.Root(), "management-discard/"+m.OwnerKey+"/"+d.ID+"/"+d.Version, func() bool { return false })
	row := ui.Row(c).FillWidth().Gap(8).Padding(6, 6).Radius(4).AlignItems(ui.Center)
	if row.FocusWithin() || !m.NoDraftHover && row.Hovered() {
		row.Background(c.Theme().Surface)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			preview := d.Preview
			if preview == "" {
				preview = d.Target
			}
			if d.Title != "" {
				ui.Text(c, d.Title).Bold().FillWidth().SingleLine().Ellipsis("…").Tooltip(d.Title)
				if d.Body != "" {
					ui.Text(c, d.Body).FillWidth().SingleLine().Ellipsis("…").Tooltip(d.Body).FontSize(11).TextColor(c.Theme().TextMuted)
				}
			} else {
				ui.Text(c, preview).FillWidth().SingleLine().Ellipsis("…").Tooltip(preview)
			}
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, d.Origin).Shrink(0).FontSize(11).TextColor(c.Theme().TextMuted)
				ui.Text(c, d.RepoName+" · "+d.Target+" · "+d.Updated).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
					Tooltip(d.RepoLocation + " · " + d.Target + " · " + d.Updated).FontSize(11).TextColor(c.Theme().TextMuted)
			})
		})
		if ui.PrimaryButton(c.Key("restore"), m.Labels.Restore).Shrink(0).Disabled(m.RestoreBusy).Clicked() {
			r.Draft = d.ID
		}
		if ui.Button(c.Key("discard"), m.Labels.Discard).Shrink(0).Disabled(m.RestoreBusy).Clicked() {
			*confirm = true
		}
	})
	if *confirm {
		ui.Text(c, m.Labels.DraftPrompt+" "+d.Preview).FillWidth().SingleLine().Ellipsis("…").Tooltip(d.Preview)
		ui.Row(c).FillWidth().Gap(6).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("cancel"), m.Labels.Cancel).Clicked() {
				*confirm = false
			}
			if ui.Button(c.Key("confirm"), m.Labels.ConfirmDiscard).Clicked() {
				r.Discard = d.ID
				*confirm = false
			}
		})
	}
	ui.Box(c).Height(1).FillWidth().Background(c.Theme().Border)
}

type scopeDraft struct {
	mode, access    string
	repos           []string
	confirm, delete bool
}

func grants(c *ui.Context, m Model, r *Report) {
	if len(m.Grants) == 0 {
		ui.Text(c, m.Labels.NoGrants).Bold()
		ui.Text(c, m.Labels.GrantHint).FillWidth().FontSize(12).TextColor(c.Theme().TextMuted)
	} else {
		grantList(c, m, r)
	}
	client := ui.Local(c.Root(), "management-client/"+m.OwnerKey, func() string { return "" })
	ui.Row(c.Key("new-grant")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c.Key("client-name"), client).Grow(1).MinWidth(0).Label(m.Labels.Client).Placeholder(m.Labels.Client)
		if ui.PrimaryButton(c, m.Labels.Create).Shrink(0).Disabled(strings.TrimSpace(*client) == "").Clicked() {
			r.CreateGrant = strings.TrimSpace(*client)
		}
	})
}

func grantList(c *ui.Context, m Model, r *Report) {
	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Gap(10).AlignItems(ui.Stretch).Children(func() {
		ui.Scroll(c.Key("clients")).Width(142).MinWidth(82).Shrink(1).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Gap(3).Justify(ui.Start).Children(func() {
				for _, grant := range m.Grants {
					status := m.Labels.Active
					if grant.Disabled {
						status = m.Labels.Disabled
					}
					if listButton(c.Key(grant.ID), grant.Name, status, grant.ID == m.SelectedClient) {
						r.Client = grant.ID
					}
				}
			})
		})
		ui.Box(c).Width(1).FillHeight().Background(c.Theme().Border)
		ui.Scroll(c.Key("rights/" + m.SelectedClient)).Grow(1).MinWidth(0).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Gap(8).Justify(ui.Start).Children(func() {
				i := slices.IndexFunc(m.Grants, func(g GrantRow) bool { return g.ID == m.SelectedClient })
				if i >= 0 {
					clientScope(c.Key(m.SelectedClient), m, m.Grants[i], r)
				}
			})
		})
	})
}

func clientScope(c *ui.Context, m Model, g GrantRow, r *Report) {
	d := ui.Local(c.Root(), "management-scope/"+m.OwnerKey+"/"+g.ID+"/"+g.Version, func() scopeDraft {
		return scopeDraft{mode: g.Mode, access: g.CLIAccess, repos: strings.Fields(g.Repositories)}
	})
	ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
		ui.Text(c, g.Name).Bold().Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		action, label := "disable", m.Labels.Disable
		if g.Disabled {
			action, label = "enable", m.Labels.Enable
		}
		if ui.Button(c.Key("toggle"), label).Clicked() {
			r.ClientAction = action
		}
		if ui.Button(c.Key("delete"), m.Labels.Delete).Clicked() {
			d.delete = true
		}
	})
	if d.delete {
		ui.Text(c, m.Labels.DeletePrompt+" "+g.Name).FillWidth()
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			if ui.Button(c.Key("cancel-delete"), m.Labels.Cancel).Clicked() {
				d.delete = false
			}
			if ui.Button(c.Key("confirm-delete"), m.Labels.ConfirmDelete).Clicked() {
				r.ClientAction = "delete"
				d.delete = false
			}
		})
	}
	if m.Secret != "" {
		ui.Text(c, m.Labels.Credential).FontSize(11).FillWidth()
		ui.Text(c, m.Secret).Selectable().Font("monospace").FillWidth()
	}
	access := 0
	switch d.access {
	case "read":
		access = 1
	case "collaborate":
		access = 2
	}
	if ui.Segmented(c.Key("cli-access"), &access, m.Labels.CLINone, m.Labels.CLIRead, m.Labels.CLICollaborate).Changed() {
		d.access, d.confirm = []string{"none", "read", "collaborate"}[access], false
	}
	mode := 0
	if d.mode == "all" {
		mode = 1
	}
	if ui.Segmented(c.Key("mode"), &mode, m.Labels.SelectedScope, m.Labels.AllScope).Changed() {
		d.mode, d.repos, d.confirm = []string{"selected", "all"}[mode], nil, false
		if d.mode == g.Mode {
			d.repos = strings.Fields(g.Repositories)
		}
	}
	if d.mode == "all" {
		ui.Text(c, m.Labels.Future).FontSize(11).FillWidth().TextColor(c.Theme().TextMuted)
	}
	for _, repo := range m.Repositories {
		key := c.Key(repo.ID)
		checked := slices.Contains(d.repos, repo.ID)
		if d.mode == "all" {
			checked = !checked
		}
		item := ui.Checkbox(key, &checked, repo.Name).Tooltip(repo.Location)
		if item.Changed() {
			d.confirm = false
			if checked != (d.mode == "all") {
				d.repos = append(d.repos, repo.ID)
				slices.Sort(d.repos)
			} else {
				d.repos = slices.DeleteFunc(d.repos, func(id string) bool { return id == repo.ID })
			}
		}
		ui.Text(key, repo.Location).FontSize(11).TextColor(c.Theme().TextMuted).FillWidth().SingleLine().Ellipsis("…").Tooltip(repo.Location).Padding(0, 0, 0, 20)
	}
	dirty := d.mode != g.Mode || d.access != g.CLIAccess || strings.Join(d.repos, " ") != g.Repositories
	if ui.Button(c.Key("save"), m.Labels.SaveScope).Disabled(!dirty).Clicked() {
		d.confirm = true
	}
	if d.confirm {
		prompt := m.Labels.ConfirmScope
		if d.mode == "all" {
			prompt = m.Labels.ConfirmAll
		}
		ui.Text(c, prompt).FillWidth()
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			if ui.Button(c.Key("cancel-scope"), m.Labels.Cancel).Clicked() {
				d.confirm = false
			}
			if ui.PrimaryButton(c.Key("confirm-scope"), m.Labels.SaveScope).Clicked() {
				r.ClientAction, r.Mode, r.Scope = "scope", d.mode, strings.Join(d.repos, " ")
				r.CLIAccess = d.access
				d.confirm = false
			}
		})
	}
}
