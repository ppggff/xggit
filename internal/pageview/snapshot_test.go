package pageview

import "testing"

func TestHeaderMessageAndTagProjectionsDetachAllContainers(t *testing.T) {
	tabs := []Tab{{ID: "a", Title: "A", ActivateKey: "activate:a"}}
	icons := []Icon{{Name: "hash"}}
	header := NewHeader(HeaderValues{ActiveID: "a"}, tabs, icons)
	tabs[0].ID = "mutated"
	icons[0].Name = "mutated"
	copy := header.Tabs()
	copy[0].ActivateKey = "wrong"
	if header.Tabs()[0].ID != "a" || header.Tabs()[0].ActivateKey != "activate:a" {
		t.Fatal("header leaks tab state")
	}
	labels := []Label{{Key: "body", Text: "original"}}
	message := NewMessage(MessageValues{OID: "oid", Message: "text", Reading: Reading{Y: 12}}, labels, nil)
	tag := NewTag(TagValues{Info: TagInfo{OID: "object", Target: "target"}}, labels, nil)
	labels[0].Text = "mutated"
	m := message.Values()
	m.Message = "mutated"
	m.Reading.Y = 99
	v := tag.Values()
	v.Info.Target = "mutated"
	if message.Text("body") != "original" || tag.Text("body") != "original" || message.Values().Message != "text" || message.Values().Reading.Y != 12 || tag.Values().Info.Target != "target" {
		t.Fatal("values or labels leak")
	}
}
