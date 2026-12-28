package commandaudit

import (
	"strings"
	"testing"
)

// A slot can be handed to a scheduler or identified by address. Neither
// the pointer nor a copy of a method authorizes editing its state.
func TestSlotControlFollowsTheTypedReceiver(t *testing.T) {
	issues := violations(t, map[string]string{
		"internal/cmdexec/slot.go": `package cmdexec
 type Slot struct { Busy bool; Seq uint64; Cancel func() }
 func (s *Slot) Stop(){}
 func (s *Slot) Start() {}
 func (s *Slot) Root() {}
 func (s *Slot) Info(){s.Busy=false}
 func(s *Slot) LoadStatus(){s.Busy=true}
 `,
		"internal/app/drivers.go": `package app
 import tasks "xggit/internal/cmdexec"
 type job = tasks.Slot
 type embedded struct{ tasks.Slot }
 type worker struct { slot job }
 func write(x *worker){ j:=&x.slot; j.Busy=true }
 func bump(x *worker){ (x.slot.Seq)++ }
 func escape(x *worker)*bool{return &(x.slot.Busy)}
 func overwrite(x *worker){ a:=&x.slot; *a=job{} }
 func replace(x *worker){ x.slot=job{} }
 func fabricate(){ _=job{Busy:true} }
 func steal(x *worker){x.slot.LoadStatus()}
 func snapshot(x *worker){x.slot.Info()}
 func invoke(x *worker){ x.slot.Stop() }
 func indirect(x *worker){ var j interface{ Stop() }=&x.slot; j.Stop() }
 func cancel(x *worker){ f:=x.slot.Cancel; f() }
 func read(x *worker, j *job) bool { x.slot.Root(); return &x.slot==j && j.Seq>0 && j.Busy }
 `,
		"internal/app/app.go": `package app
 func (a *App) runTask(x *worker){ later:=x.slot.Start; later() }
 `,
		"internal/feature/sample/f.go": `package sample
 import "xggit/internal/cmdexec"
 func mutate(p *cmdexec.Slot){p.Seq=3}
 `,
	})
	for _, name := range []string{"write", "bump", "escape", "overwrite", "replace", "fabricate", "steal", "*Slot.LoadStatus", "*Slot.Info", "snapshot", "invoke", "indirect", "cancel", "*App.runTask", "mutate", "embedded"} {
		if !strings.Contains(issues, ":"+name+"\n") {
			t.Errorf("accepted slot mutation in %s", name)
		}
	}
	if strings.Contains(issues, ":read\n") {
		t.Fatal("slot identity and projections must stay readable", issues)
	}
}

func TestSlotAccessStaysWithItsOwner(t *testing.T) {
	judgeControllers(t, "internal/app/shortcut.go", `package app
 type page struct{}
 func(*page) stopPrimaryRead(){}
 func(*page) primaryReadSlot()*int{return nil}
 type App struct{ p *page }
 `, []string{
		"a.p.stopPrimaryRead()",
		"ref := a.p; _=ref.primaryReadSlot()",
		"f := (*page).stopPrimaryRead; f(a.p)",
		"later:=a.p.primaryReadSlot; _=later",
	}, nil)
}
