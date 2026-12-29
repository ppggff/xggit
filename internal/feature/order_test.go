package feature

import (
	"testing"
)

func TestPublicOrderAndPageParametersAreIndependent(t *testing.T) {
	first := PublicOrder()
	if len(first) == 0 {
		t.Fatal("empty order")
	}
	id := first[0]
	first[0] = "changed"
	if PublicOrder()[0] != id {
		t.Fatal("lent public schema")
	}
	args := PageParameters(nil)
	if len(args) != 2 || args[0].Name != "repository" || args[0].Required || args[1].Name != "page" || !args[1].Required {
		t.Fatal(args)
	}
	prior := PageParameters([]Parameter{{Name: "page", Title: "target"}, {Name: "repository", Required: true}})
	if len(prior) != 2 || prior[0].Title != "target" || !prior[0].Required || !prior[1].Required {
		t.Fatal(prior)
	}
}
