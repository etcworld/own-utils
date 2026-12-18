package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrimGoCacheDeletesOldestAndKeepsProtected(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	mk := func(name string, age time.Duration) string {
		p := filepath.Join(dir, "ab", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 1<<20), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	oldest := mk("a", 48*time.Hour)
	old := mk("b", 24*time.Hour)
	fresh := mk("c", 10*time.Minute)

	// Cap of 1 MiB: wants to delete two files, but "c" is protected.
	res, err := trimGoCache(dir, 1.0/1024, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if res.Deleted != 2 {
		t.Fatalf("deleted %d, want 2", res.Deleted)
	}
	for _, p := range []string{oldest, old} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s should be deleted", p)
		}
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("protected file deleted: %v", err)
	}

	// Under the cap: nothing happens.
	res, err = trimGoCache(dir, 10, 2*time.Hour)
	if err != nil || res.Deleted != 0 {
		t.Fatalf("got %+v, %v; want no deletion", res, err)
	}
}
