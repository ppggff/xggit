package commandaudit

import (
	"strings"
	"testing"
)

func TestOnlyAdmissionCanRetainExecutions(t *testing.T) {
	issues := violations(t, map[string]string{
		"internal/cmdexec/retained.go": `package cmdexec
 type Executions struct{ value int }
 func (*Executions) Remember(){}
 func (Executions) Len()int{return 0}`,
		"internal/app/other.go": `package app
 import "xggit/internal/cmdexec"
 type runtime struct{ cmdexec.Executions }
 func replace(x,y *runtime){ x.Executions=y.Executions }
 func call(x *runtime){ x.Remember() }
 func keep(x *runtime){ f:=x.Executions.Remember;f() }
 func hold(x *runtime){ _=&x.Executions }
 func show(x *runtime){ _=x.Len() }`,
	})
	for _, name := range []string{"replace", "call", "keep", "hold"} {
		if !strings.Contains(issues, "app/other.go:"+name) {
			t.Error(name, issues)
		}
	}
	if strings.Contains(issues, "app/other.go:show") {
		t.Error(issues)
	}
}
