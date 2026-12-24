package colors

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/themeedit"
	"xggit/internal/viewui"
)

func own(base string, changed map[string]string) Palette {
	return New("", &themeedit.Definition{Version: 1, Base: base, Colors: changed})
}

func TestBuiltinThemesAreKnownAndDistinct(t *testing.T) {
	keys := map[ui.Theme]string{}
	for _, theme := range Builtin {
		if !Known(theme.ID) || Label(theme.ID) != theme.Label {
			t.Error(theme, Label(theme.ID))
		}
		built := *Theme(theme.ID)
		if other, ok := keys[built]; ok {
			t.Error(theme.ID, "looks like", other)
		}
		keys[built] = theme.ID
		if strings.HasSuffix(theme.ID, "-light") && built.Dark || strings.HasSuffix(theme.ID, "-dark") && !built.Dark {
			t.Error(theme.ID, "dark", built.Dark)
		}
	}
	if Known("missing") || Known("custom:x") || Known("system") {
		t.Error("knows a theme that is not built in")
	}
	if *Theme("missing") != *Theme("") {
		t.Error("an unknown theme is not the first one")
	}
	if Theme(System(true)).Dark == Theme(System(false)).Dark {
		t.Error("the system themes do not follow the appearance")
	}
	Theme("gitweb").Text = ui.Color{}
	if *Theme("gitweb") == (ui.Theme{}) || Theme("gitweb").Text == (ui.Color{}) {
		t.Error("a built-in theme can be written to")
	}
}

func TestSmallTextIsReadableOnSelections(t *testing.T) {
	for _, builtin := range Builtin {
		theme := Theme(builtin.ID)
		for _, selected := range []bool{false, true} {
			bg := theme.Background
			if selected {
				bg = theme.Accent
			}
			if ratio := viewui.Contrast(linkForeground(theme.Dark, selected), bg); ratio < 4.5 {
				t.Errorf("%s selected %v link %.3f", builtin.ID, selected, ratio)
			}
			minor := theme.TextMuted
			if selected {
				minor = theme.AccentText
			}
			if ratio := viewui.Contrast(minor, bg); ratio < 4.5 {
				t.Errorf("%s selected %v minor text %.3f", builtin.ID, selected, ratio)
			}
			for _, status := range []string{"A", "M", "D", "R100", "C100", "U", "?", "submodule", ""} {
				if ratio := viewui.Contrast(statusColor(status, theme.Dark, selected), bg); ratio < 4.5 {
					t.Errorf("%s selected %v status %q %.3f", builtin.ID, selected, status, ratio)
				}
			}
		}
	}
}

func TestLinkIsReadableOnAnyBackground(t *testing.T) {
	if Link(nil) != Link(Theme("")) {
		t.Error("without a theme")
	}
	for _, dark := range []bool{false, true} {
		for _, background := range []string{"#000000", "#ffffff", "#8fc7ff", "#064f9e", "#777777"} {
			theme := &ui.Theme{Dark: dark, Background: ui.Hex(background), Text: ui.Hex(background)}
			if ratio := viewui.Contrast(Link(theme), theme.Background); ratio < 4.5 {
				t.Errorf("dark %v on %s %.2f", dark, background, ratio)
			}
		}
	}
}

func TestPrismRegionsAndIconsAreReadable(t *testing.T) {
	for _, name := range []string{"prism-dark", "prism-light"} {
		theme := Theme(name)
		p := New(name, nil)
		distinct := map[ui.Color]bool{}
		for _, region := range []string{"toolbar", "sidebar", "detail"} {
			bg := p.Region(theme, region)
			distinct[bg] = true
			colors := []ui.Color{theme.Text, theme.TextMuted}
			for _, icon := range iconNames {
				colors = append(colors, p.Icon(icon))
			}
			for _, fg := range colors {
				if ratio := viewui.Contrast(fg, bg); ratio < 4.5 {
					t.Errorf("%s/%s %s %.2f", name, region, Hex(fg), ratio)
				}
			}
		}
		if len(distinct) != 3 {
			t.Error(name, "regions look the same")
		}
	}
	plain := Theme("gitweb")
	p := New("gitweb", nil)
	if p.Region(plain, "detail") != plain.Background || p.Region(plain, "toolbar") != plain.Surface || p.Icon("branch") != plain.TextMuted {
		t.Error("another theme has colored regions")
	}
}

func TestAccentThemesColorOnlyControls(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		neutral, accent := Theme("macos-"+mode), Theme("accent-"+mode)
		if neutral.Background != accent.Background || neutral.Surface != accent.Surface {
			t.Error("accent theme tinted large surfaces", mode)
		}
		plain, colored := New("macos-"+mode, nil), New("accent-"+mode, nil)
		for _, role := range widgetRoles {
			if plain.Decorated(role) || !colored.Decorated(role) {
				t.Error(mode, role, plain.Decorated(role), colored.Decorated(role))
			}
		}
		borders := map[ui.Color]bool{}
		for _, role := range []string{"input.border", "select.border", "action.border"} {
			borders[colored.Widget(role)] = true
			if ratio := viewui.Contrast(colored.Widget(role), accent.Surface); ratio < 3 {
				t.Errorf("%s %s %.2f", mode, role, ratio)
			}
			if plain.Widget(role) != neutral.Border {
				t.Error("plain", role)
			}
		}
		if len(borders) != 3 || colored.Widget("primary.background") == colored.Widget("primary.hover") {
			t.Error("controls look the same", mode)
		}
		if ratio := viewui.Contrast(colored.Widget("primary.text"), colored.Widget("primary.background")); ratio < 4.5 {
			t.Error("primary button", ratio)
		}
		if plain.Widget("primary.background") != neutral.Accent || plain.Widget("primary.hover") != neutral.AccentHover || plain.Widget("primary.pressed") != neutral.AccentPressed || plain.Widget("primary.text") != neutral.AccentText || plain.Widget("icon") != neutral.TextMuted {
			t.Error("plain primary button", mode)
		}
	}
}

func TestStatusNamesWhatHappenedToAFile(t *testing.T) {
	names := map[string]bool{}
	for status, letter := range map[string]string{"M": "M", "T": "T", "A": "A", "D": "D", "R100": "R", "C75": "C", "?": "?", "UU": "U", "submodule": "S"} {
		got, name := Status(status)
		if got != letter || name == "" {
			t.Error(status, got, name)
		}
		names[name] = true
	}
	if len(names) != 8 { // a change of type is a modification
		t.Error(names)
	}
}

// Every role that can be edited reaches what is drawn, and no other.
func TestEachRoleColorsWhatItNames(t *testing.T) {
	theme := Theme("gitweb")
	statuses := map[string]string{"file": "", "added": "A", "modified": "T", "deleted": "D", "renamed": "R90", "copied": "C90", "conflict": "UU", "untracked": "?", "submodule": "submodule"}
	drawn := func(p Palette) map[string]ui.Color {
		all := map[string]ui.Color{}
		for role, status := range statuses {
			all["status."+role] = p.Status(status, false)
			all["status."+role+".selected"] = p.Status(status, true)
		}
		for _, name := range iconNames {
			all["icon."+name] = p.Icon(name)
		}
		for _, role := range widgetRoles {
			all["widget."+role] = p.Widget(role)
		}
		for _, region := range []string{"toolbar", "sidebar", "detail"} {
			all["region."+region] = p.Region(theme, region)
		}
		for _, kind := range []string{"branch", "remote", "tag", "tracking", "worktree"} {
			all["ref."+kind+".background"], all["ref."+kind+".text"] = p.Badge(kind, false)
		}
		all["search.match.background"], all["search.match.text"] = p.Match(false)
		for i, c := range p.Graph(false) {
			all["graph."+string(rune('1'+i))] = c
		}
		code := p.Code(theme)
		for _, role := range syntaxRoles {
			all["syntax."+role.name] = code.Tokens[role.kind].Color
		}
		all["editor.Added"], all["editor.Background"] = code.Added, code.Background
		return all
	}
	defaults, roles := Defaults("gitweb")
	before := drawn(own("gitweb", nil))
	for role, color := range before {
		if defaults[role] != Hex(color) {
			t.Error("default of", role, defaults[role], Hex(color))
		}
	}
	for _, role := range roles {
		if _, ok := before[role.ID]; !ok {
			if !strings.HasPrefix(role.ID, "ui.") && !strings.HasPrefix(role.ID, "editor.") && role.ID != "icon.selected" && !strings.HasPrefix(role.ID, "search.navigation.") {
				t.Error("nothing is drawn with", role.ID)
			}
			continue
		}
		changed := own("gitweb", map[string]string{role.ID: "#12345678"})
		for name, color := range drawn(changed) {
			want := before[name]
			if name == role.ID {
				want = ui.Hex("#12345678")
			}
			if color != want {
				t.Errorf("%s made %s %s", role.ID, name, Hex(color))
			}
		}
	}
	if icon := own("gitweb", map[string]string{"icon.default": "#123456"}).Icon("no such icon"); icon != ui.Hex("#123456") {
		t.Error("icon without a role", icon)
	}
}

func TestOwnColorsApplyOnlyWhereTheirThemeIsDrawn(t *testing.T) {
	p := own("macos-dark", map[string]string{"ui.Text": "#102030", "icon.branch": "#405060", "widget.icon": "#708090", "status.added": "short"})
	theme := p.Theme()
	if theme.Text != ui.Hex("#102030") || theme.Background != Theme("macos-dark").Background {
		t.Error("theme", theme)
	}
	if in := p.In(theme); in.Icon("branch") != ui.Hex("#405060") || in.Control("branch") != ui.Hex("#708090") {
		t.Error("where it is drawn")
	}
	other := Theme("macos-dark")
	in := p.In(other)
	if in.Icon("branch") != other.TextMuted || in.Control("branch") != other.TextMuted || in.Decorated("icon") || in.Own("icon.branch", ui.Color{}) != (ui.Color{}) {
		t.Error("where another theme is drawn")
	}
	theme.Text = ui.Color{}
	if p.Theme().Text != ui.Hex("#102030") {
		t.Error("the theme can be written to")
	}
	if p.Status("A", false) != statusColor("A", true, false) {
		t.Error("used a color that cannot be read")
	}
	var none Palette
	if none.Theme() != nil || none.In(other).Icon("branch") != other.TextMuted || none.Own("x", ui.Hex("#111111")) != ui.Hex("#111111") {
		t.Error("before a theme is chosen")
	}
}

func TestBaseThemeKeepsItsEffectsWhenSurfacesChange(t *testing.T) {
	for _, base := range []string{"prism-dark", "prism-light", "accent-dark", "accent-light"} {
		p, plain := own(base, map[string]string{"ui.Background": "#102030", "ui.Focus": "#ef90ab"}), New(base, nil)
		p = p.In(p.Theme())
		for _, icon := range []string{"branch", "folder"} {
			if p.Icon(icon) != plain.Icon(icon) {
				t.Error(base, icon)
			}
		}
		if p.Decorated("input.border") != plain.Decorated("input.border") || p.Widget("input.border") != plain.Widget("input.border") {
			t.Error(base, "controls")
		}
	}
	// Muted text is what icons without a color of their own follow.
	p := own("gitweb", map[string]string{"ui.TextMuted": "#123456"})
	if p.Icon("branch") != ui.Hex("#123456") {
		t.Error("icons do not follow the text")
	}
}

func TestControlIsDecoratedByItsOwnColors(t *testing.T) {
	p := own("gitweb", map[string]string{"widget.primary.hover": "#123456", "widget.input.border": Hex(Theme("gitweb").Border)})
	for role, want := range map[string]bool{"primary": true, "primary.hover": true, "primary.text": false, "input.border": false, "icon": false} {
		if p.Decorated(role) != want {
			t.Error(role, !want)
		}
	}
}

func TestKeyChangesWithTheColorsOfTheUser(t *testing.T) {
	keys := []string{
		New("", nil).Key(),
		own("gitweb", nil).Key(),
		own("ocean", nil).Key(),
		own("gitweb", map[string]string{"graph.1": "#111111"}).Key(),
		own("gitweb", map[string]string{"graph.1": "#111112"}).Key(),
		own("gitweb", map[string]string{"graph.2": "#111111"}).Key(),
	}
	slices.Sort(keys)
	if len(slices.Compact(keys)) != 6 {
		t.Error(keys)
	}
	if own("gitweb", map[string]string{"a": "1", "b": "2", "c": "3"}).Key() != own("gitweb", map[string]string{"c": "3", "b": "2", "a": "1"}).Key() {
		t.Error("the order of the roles counts")
	}
}

func TestCodeFollowsItsTheme(t *testing.T) {
	light, dark := Theme("gitweb"), Theme("macos-dark")
	if code := Code(light); code.Background != light.Background || code.Text != light.Text || code.Cursor != light.Text || code.Added == editor.DefaultTheme(light).Added {
		t.Error("light", code.Background, code.Text)
	}
	if code := Code(dark); code.Cursor != dark.Text || code.Added != editor.DefaultTheme(dark).Added {
		t.Error("dark")
	}
	code := own("gitweb", map[string]string{"editor.Added": "#10ef90"}).Code(light)
	if code.Added != ui.Hex("#10ef90") || code.Deleted != Code(light).Deleted {
		t.Error("own", code.Added)
	}
}

func TestRolesHaveNamesAndGroups(t *testing.T) {
	defaults, roles := Defaults("prism-light")
	if len(roles) != len(defaults) {
		t.Error(len(roles), len(defaults))
	}
	for _, role := range roles {
		if _, err := Parse(defaults[role.ID]); err != nil {
			t.Error(role.ID, err)
		}
		if !slices.ContainsFunc(Groups, func(g Named) bool { return g.Label == role.Group }) {
			t.Error("no group", role)
		}
		for _, part := range strings.Split(role.ID, ".") {
			if _, ok := roleWords[part]; !ok && !strings.Contains("12345", part) {
				t.Errorf("no word for %q in %s", part, role.ID)
			}
		}
	}
	if got := RoleLabel("graph.1", strings.ToUpper); got != strings.ToUpper(roleWords["graph"])+" · 1" {
		t.Error(got)
	}
}

func TestCompleteKeepsWhatAnOlderThemeLookedLike(t *testing.T) {
	old := themeedit.Definition{Version: 1, Base: "gitweb", Colors: map[string]string{"ui.Text": "#111111", "ui.TextMuted": "#222222", "ui.AccentText": "#333333", "icon.star": "#444444"}}
	saved := maps.Clone(old.Colors)
	full := Complete(old)
	defaults, _ := Defaults("gitweb")
	for role, want := range map[string]string{"icon.file": "#222222", "icon.star": "#444444", "icon.selected": "#333333", "search.navigation.text": "#111111", "search.navigation.text.selected": "#333333", "status.added": defaults["status.added"]} {
		if full.Colors[role] != want {
			t.Error(role, full.Colors[role], want)
		}
	}
	if len(full.Colors) != len(defaults) || !maps.Equal(old.Colors, saved) {
		t.Error("completed", len(full.Colors), old.Colors)
	}
	// The icons of a multicolor theme never followed the text.
	old.Base = "prism-dark"
	if defaults, _ = Defaults("prism-dark"); Complete(old).Colors["icon.file"] != defaults["icon.file"] {
		t.Error("prism icons")
	}
	for _, unknown := range []themeedit.Definition{{Version: 2, Base: "gitweb"}, {Version: 1, Base: "missing"}} {
		if len(Complete(unknown).Colors) != 0 {
			t.Error("completed", unknown)
		}
	}
}

func TestContrastNamesWhatIsHardToRead(t *testing.T) {
	same := func(s string) string { return s }
	if warning, fg, bg := Contrast(themeedit.Definition{Base: "gitweb"}, same); warning != "" || fg != Theme("gitweb").Text && fg != Theme("gitweb").AccentText || bg == fg {
		t.Error("readable theme", warning)
	}
	warning, fg, bg := Contrast(themeedit.Definition{Base: "gitweb", Colors: map[string]string{"ui.AccentText": "#111111", "ui.Accent": "#111111"}}, same)
	if warning != "强调文字 / 强调色 1.00∶1 · 建议至少 4.5∶1" || fg != ui.Hex("#111111") || bg != ui.Hex("#111111") {
		t.Error(warning, fg, bg)
	}
	// Between what large and small text need.
	warning, _, _ = Contrast(themeedit.Definition{Base: "gitweb", Colors: map[string]string{"ui.AccentText": "#ffffff", "ui.Accent": "#808080"}}, same)
	if warning != "强调文字 / 强调色 3.95∶1 · 建议至少 4.5∶1" {
		t.Error(warning)
	}
}

func TestColorsAreReadAsTheyAreWritten(t *testing.T) {
	for _, hex := range []string{"#010203", "#01020304", "#abcdef"} {
		c, err := Parse(hex)
		if err != nil || Hex(c) != hex {
			t.Error(hex, Hex(c), err)
		}
	}
	for _, bad := range []string{"", "#fff", "red", "#gg0000", "#123456789"} {
		if _, err := Parse(bad); err == nil {
			t.Error("read", bad)
		}
	}
}
