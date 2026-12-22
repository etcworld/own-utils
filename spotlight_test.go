package main

import (
	"strings"
	"testing"
	"time"
)

func TestChurnKey(t *testing.T) {
	home := "/Users/u"
	cases := map[string]string{
		"/Users/u/Library/Containers/com.docker.docker/Data/vms/0": "/Users/u/Library/Containers/com.docker.docker",
		"/Library/Vendor/agent/db/x.db":                            "/Library/Vendor/agent",
		"/Users/u/notes.txt":                                       "/Users/u/notes.txt",
		"/Users/uother/a/b/c/d":                                    "/Users/uother/a",
	}
	for in, want := range cases {
		if got := churnKey(in, home); got != want {
			t.Errorf("churnKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSpotlightAlertNamesIndexedFoldersAndEffect(t *testing.T) {
	c := defaultConfig()
	s := Snapshot{SpotlightCPU: 40, Spotlight: SpotlightFinding{At: time.Now(), Folders: []FolderChurn{
		{Path: "/x/busy", Events: 900, Indexed: true},
		{Path: "/x/tmp", Events: 2000, Indexed: false},
	}}}
	a := spotlightAlert(c, s)
	if a == nil || a.Level != Warn {
		t.Fatalf("expected a warning, got %+v", a)
	}
	all := strings.Join(a.Lines, "\n")
	if !strings.Contains(all, "/x/busy") || strings.Contains(all, "/x/tmp") {
		t.Fatalf("only the indexed folder belongs in the list: %v", a.Lines)
	}
	if !strings.Contains(all, "Time Machine") {
		t.Fatalf("the effect of excluding must be stated: %v", a.Lines)
	}
	if len(a.Actions) != 2 || !strings.Contains(a.Actions[0].Command, "/x/busy") {
		t.Fatalf("actions: %+v", a.Actions)
	}
	s.SpotlightCPU = 5
	if spotlightAlert(c, s) != nil {
		t.Fatalf("no alert once Spotlight is quiet")
	}
}
