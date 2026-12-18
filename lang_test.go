package main

import "testing"

func TestSetLangExplicit(t *testing.T) {
	defer func() { lang = "en" }()
	setLang("tr")
	if T("evet", "yes") != "evet" {
		t.Fatalf("tr not applied")
	}
	setLang("en")
	if T("evet", "yes") != "yes" {
		t.Fatalf("en not applied")
	}
}
