package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanGoWorkDirs(t *testing.T) {
	tmp := t.TempDir()
	old := time.Now().Add(-10 * time.Hour)
	mk := func(name string, age time.Time) string {
		dir := filepath.Join(tmp, name)
		sub := filepath.Join(dir, "b001")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "x.test"), make([]byte, 1024), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{sub, dir} {
			if err := os.Chtimes(p, age, age); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	stale := mk("go-build111", old)
	inUse := mk("go-build222", old)
	fresh := mk("go-build333", time.Now())
	other := mk("go-build444-not-ours", old)
	unrelated := mk("tmp.abc", old)

	n, _ := cleanGoWorkDirs(tmp, 6*time.Hour, map[string]bool{"go-build222": true})
	if n != 1 {
		t.Fatalf("removed %d, want 1", n)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale dir should be removed")
	}
	for _, d := range []string{inUse, fresh, other, unrelated} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s should be kept: %v", d, err)
		}
	}
}

func TestGoWorkDirsInUse(t *testing.T) {
	procs := []Proc{
		{Comm: "/var/folders/x/T/go-build123/b001/horizontalservice.test"},
		{Comm: "/usr/bin/go"},
	}
	used := goWorkDirsInUse(procs)
	if !used["go-build123"] || len(used) != 1 {
		t.Fatalf("got %v", used)
	}
}
