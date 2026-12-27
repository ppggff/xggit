package commandaudit

import "testing"

func TestRepositoryPublicationRequiresTheOwningOperation(t *testing.T) {
	judgeControllers(t, "internal/app/shortcut.go", `package app
 type App struct{}
 type session struct{}
 type page struct{}
 func (*session) installReferences(){}
 func (*session) acceptSource(){}
 func (*session) installDisplayName(){}
 func (*page) invalidateMembership(){}
 func (*page) installOpeningOptions(){}
 `, []string{
		"s:=new(session); x:=s; x.installReferences()",
		"s:=new(session); delayed:=s.acceptSource; delayed()",
		"(*session).installDisplayName(nil)",
		"p:=new(page); p.invalidateMembership()",
		"p:=new(page); p.installOpeningOptions()",
	}, nil)
}
