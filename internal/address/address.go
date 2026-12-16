// Package address describes xggit objects without invoking Git or touching UI state.
package address

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var alias = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,62}$")
var line = regexp.MustCompile("^L([1-9][0-9]{0,8})(-L([1-9][0-9]{0,8}))?$")

func Space(s string) bool { return s == "app" || s == "git" || s == "ui" || s == "collab" }
func Alias(s string) bool { return alias.MatchString(s) && !Space(s) }

type Address struct {
	Repo, Space, Path string
	Query             url.Values
	Start, End        int
}

func (a Address) String() string {
	host, p := a.Space, a.Path
	q := url.Values{}
	for k, v := range a.Query {
		q[k] = v
	}
	if a.Repo != "" {
		if Alias(a.Repo) {
			host = a.Repo
			p = a.Space
			if a.Path != "" {
				p += "/" + a.Path
			}
		} else {
			q.Set("repo", a.Repo)
		}
	}
	if p != "" {
		p = "/" + p
	}
	u := url.URL{Scheme: "xggit", Host: host, Path: p, RawQuery: q.Encode()}
	if a.Start > 0 {
		u.Fragment = fmt.Sprintf("L%d", a.Start)
		if a.End > a.Start {
			u.Fragment += fmt.Sprintf("-L%d", a.End)
		}
	}
	return u.String()
}
func Parse(raw string) (Address, error) {
	bad := func() (Address, error) {
		return Address{}, errors.New("invalid xggit URI: expected xggit://[alias/]git|ui|app|collab/path")
	}
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 16384 || u.Scheme != "xggit" || u.Host == "" || u.User != nil || strings.Contains(u.Host, ":") || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
		return bad()
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return bad()
	}
	for k, v := range q {
		if k == "" || len(v) != 1 || v[0] == "" || strings.IndexFunc(v[0], unicode.IsControl) >= 0 {
			return bad()
		}
	}
	a := Address{Space: u.Host, Path: strings.TrimPrefix(u.Path, "/"), Query: q, Repo: q.Get("repo")}
	delete(q, "repo")
	if strings.Contains(a.Repo, "://") {
		loc, e := url.Parse(a.Repo)
		if e != nil || loc.Scheme != "ssh" || loc.Hostname() == "" || loc.RawQuery != "" || loc.Fragment != "" {
			return bad()
		}
		if _, ok := loc.User.Password(); ok {
			return bad()
		}
	}
	if !Space(a.Space) {
		if !Alias(a.Space) || a.Repo != "" {
			return bad()
		}
		a.Repo = a.Space
		a.Space, a.Path, _ = strings.Cut(a.Path, "/")
	}
	if !Space(a.Space) || a.Space == "app" && a.Repo != "" || strings.IndexFunc(a.Path, unicode.IsControl) >= 0 {
		return bad()
	}
	if a.Path != "" {
		for _, s := range strings.Split(a.Path, "/") {
			if s == "" || s == "." || s == ".." {
				return bad()
			}
		}
	}
	if u.Fragment != "" {
		m := line.FindStringSubmatch(u.Fragment)
		if m == nil {
			return bad()
		}
		a.Start, _ = strconv.Atoi(m[1])
		a.End = a.Start
		if m[3] != "" {
			a.End, _ = strconv.Atoi(m[3])
		}
		if a.End < a.Start {
			return bad()
		}
	}
	return a, nil
}

// UIFileList identifies the ordered file pane, not its current selection
// or a navigation action. Both the client and the server use this scope.
func (a Address) UIFileList() bool {
	if a.Space != "ui" {
		return false
	}
	region := strings.TrimPrefix(a.Path, "current/")
	if rest, ok := strings.CutPrefix(a.Path, "tabs/"); ok {
		_, region, _ = strings.Cut(rest, "/")
	}
	return region == "files" || region == "files/items"
}

func (a Address) Get(k string) string { return a.Query.Get(k) }
func (a Address) Child(path string) Address {
	b := Address{Repo: a.Repo, Space: a.Space, Path: path}
	for _, key := range []string{"source", "worktree"} {
		if v := a.Get(key); v != "" {
			b = b.With(key, v)
		}
	}
	return b
}
func (a Address) With(k, v string) Address {
	q := url.Values{}
	for key, vals := range a.Query {
		q[key] = vals
	}
	q.Set(k, v)
	a.Query = q
	return a
}
