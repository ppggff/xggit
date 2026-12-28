package settings

import (
	"testing"
)

func TestExecutableFormReadsDraftOnlyWhenOpen(t *testing.T) {
	var s State
	s.form.GitExecutable = "draft"
	if FormExecutable(s, "installed") != "installed" {
		t.Fatal("used closed draft")
	}
	s.open = true
	if FormExecutable(s, "installed") != "draft" {
		t.Fatal("ignored draft")
	}
}
