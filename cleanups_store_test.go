package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupsSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "own-utils", "cleanups.json")
	first := newMonitor(defaultConfig())
	first.loadCleanups(path)
	first.recordCleanup("gocache", 4)
	first.recordCleanup("workdirs", 1.5)

	second := newMonitor(defaultConfig())
	second.loadCleanups(path)
	c := second.cleanups
	if len(c.Events) != 2 || c.Events[0].Kind != "workdirs" || c.GoCache != 4 || c.GoWorkDirs != 1.5 {
		t.Fatalf("after restart: %+v", c)
	}
}

func TestLoadCleanupsResetsOldDayKeepsEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cleanups.json")
	old := CleanupTotals{Day: "2000-01-01", GoCache: 9, Events: []CleanupEvent{{At: time.Now().Add(-48 * time.Hour), Kind: "gocache", GB: 9}}}
	if err := saveCleanups(path, old); err != nil {
		t.Fatal(err)
	}
	m := newMonitor(defaultConfig())
	m.loadCleanups(path)
	if m.cleanups.GoCache != 0 || len(m.cleanups.Events) != 1 {
		t.Fatalf("got %+v", m.cleanups)
	}
}

func TestLoadCleanupsIgnoresBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cleanups.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newMonitor(defaultConfig())
	m.loadCleanups(path)
	if len(m.cleanups.Events) != 0 {
		t.Fatalf("got %+v", m.cleanups)
	}
}
