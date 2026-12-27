package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageEventAndReadTargetAudit(t *testing.T) {
	root := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		if file, ok := strings.CutPrefix(name, "internal/app/"); ok {
			writeSource(t, root, file, src)
			return
		}
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module xggit\n\ngo 1.27\n")
	tabs, err := os.ReadFile("../workspacenav/tabs.go")
	if err != nil {
		t.Fatal(err)
	}
	write("internal/workspacenav/tabs.go", string(tabs))
	write("internal/exampleui/action.go", `package exampleui
type Action struct{ Value string }
type Report struct{ Actions []Action }`)
	write("internal/cmdexec/arguments.go", "package cmdexec\ntype Empty struct{}\n")
	write("internal/app/host.go", `package app
import (
 "context"
 "xggit/internal/cmdexec"
 nav "xggit/internal/workspacenav"
 widget "xggit/internal/exampleui"
)
type page struct{id,body string}
type session struct{pages nav.Tabs[*page]}
type App struct{sessions nav.Tabs[*session]}
type pagePayload struct{cmdexec.Empty;Page,Repository,Path string}
type commandArgs = pagePayload
type UICommandRequest struct{Arguments []byte}
type notice = widget.Report
func (a *App) current()*session{return a.sessions.Current()}
func (s *session) current()*page{return s.pages.Current()}
func show(commandArgs){}
func paint(){}
func pathPointer(p *page,r notice){args:=commandArgs{Page:p.id}; path:=&args.Path; *path=r.Actions[0].Value; show(args)}
func(a *App) consume(p *page,r notice){id:=p.id;show(commandArgs{Page:id,Path:r.Actions[0].Value})}
func(a *App) read(s *session,p *page) func(context.Context)(func(),error){
 return func(context.Context)(func(),error){return func(){p.body="original";if a.current()==s && s.current()==p{paint()}},nil}
}
type unrelated struct{}
func(unrelated) current()*page{return nil}
func allowed(context.Context)(func(),error){return func(){_=unrelated{}.current()},nil}
`)
	scan := func() string {
		t.Helper()
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range Check(r, reviewed(r)) {
			if strings.HasPrefix(s, "unbound page target:") {
				out = append(out, s)
			}
		}
		return strings.Join(out, "\n")
	}
	if issues := scan(); issues != "" {
		t.Fatal(issues)
	}
	write("internal/app/direct.go", `package app
import "context"
func(a *App) worker(context.Context)(func(),error){return func(){a.current().current().body="wrong"},nil}`)
	write("internal/app/getter.go", `package app
func(a *App) choose()*page {return a.sessions.Current().current()}
func(a *App) dispatch(r notice){a.choose().body=r.Actions[0].Value}`)
	write("internal/app/returned.go", `package app
import "context"
func(a *App) later() {a.current().current().body="wrong"}
func(a *App) work(context.Context)(func(),error){f:=a.later;return f,nil}`)
	write("internal/app/helper.go", `package app
import "context"
func(a *App) install(value string){a.current().current().body=value}
func(a *App) helperWorker(context.Context)(func(),error){return func(){a.install("wrong")},nil}`)
	write("internal/feature/discussion/draft.go", `package discussion
func DraftRequest(_ int,repository,page,editor string){}`)
	write("internal/app/draft_route.go", `package app
import d "xggit/internal/feature/discussion"
func routeDraft(r notice){d.DraftRequest(0,r.Actions[0].Value,r.Actions[0].Value,"")}`)
	write("internal/app/routed.go", `package app
func(a *App) route(r notice){foreign:=r.Actions[0].Value;args:=commandArgs{Page:foreign};args.Repository=foreign;show(args)}`)
	write("internal/app/raw.go", `package app
func raw(r notice) UICommandRequest {return UICommandRequest{Arguments:[]byte(r.Actions[0].Value)}}`)
	write("internal/app/indirect.go", `package app
func routePath(value string){show(commandArgs{Page:value})}
func indirect(r notice){routePath(r.Actions[0].Value)}`)
	write("internal/app/local_callback.go", `package app
import "context"
func(a *App) queued(r string) func(context.Context)(func(),error){
 apply:=func(){a.current().current().body=r}
 return func(context.Context)(func(),error){return func(){apply()},nil}
}`)
	write("internal/app/alias.go", `package app
func two(s string)(string,bool){return s,true}
func mixed(p *page,r notice){id:=p.id;id,_=two(r.Actions[0].Value);var args commandArgs;dst:=&args;dst.Page=id;show(args)}`)
	write("internal/exampleui/more.go", `package exampleui
type route struct{ PageID string }
type Input struct { Address []route }`)
	write("internal/app/event_shape.go", `package app
import w "xggit/internal/exampleui"
func change(w.Input){}`)
	write("internal/app/tuple.go", `package app
func routeTuple(r notice){var args commandArgs;args.Page,_=two(r.Actions[0].Value);args.Repository,_=two(r.Actions[0].Value);show(args)}`)
	write("internal/app/omitted.go", `package app
func(a *App)invokeCommand(id,source string,args commandArgs){if args.Page==""{args.Page=a.current().current().id};show(args)}
func(a *App)receiveReport(r notice){a.invokeCommand("file.select","button",commandArgs{Path:r.Actions[0].Value})}`)
	write("internal/app/fieldptr.go", `package app
func pointerRoute(r notice){var args commandArgs; page, repo := &args.Page, &args.Repository; *page, *repo = r.Actions[0].Value, r.Actions[1].Value; show(args)}
func rawPointer(r notice) UICommandRequest {var request UICommandRequest; payload:=&request.Arguments; *payload=[]byte(r.Actions[0].Value); return request}`)
	out := scan()
	for file, want := range map[string][]string{
		"direct.go":         {"App.current", "session.current"},
		"getter.go":         {"workspacenav.Tabs.Current"},
		"returned.go":       {"App.current"},
		"helper.go":         {"App.current"},
		"draft_route.go":    {"event supplies command Page", "event supplies command Repository"},
		"routed.go":         {"event supplies command Page", "event supplies command Repository"},
		"raw.go":            {"event supplies command Arguments"},
		"indirect.go":       {"event supplies command Page"},
		"omitted.go":        {"App.current", "session.current"},
		"fieldptr.go":       {"event takes address of command Page", "event takes address of command Repository", "event takes address of command Arguments"},
		"tuple.go":          {"event supplies command Page", "event supplies command Repository"},
		"alias.go":          {"event supplies command Page"},
		"local_callback.go": {"session.current"},
		"event_shape.go":    {"page event carries route Address.PageID"},
	} {
		for _, reason := range want {
			found := false
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, "/"+file+":") && strings.HasSuffix(line, reason) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("missing %s / %s in %s", file, reason, out)
			}
		}
	}
}
