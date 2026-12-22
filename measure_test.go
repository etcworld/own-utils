package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMeasureTargetsSkipsAppleFolders(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"com.apple.Music", "com.apple.iTunes", "go-build", "JetBrains"} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := measureTargets(dir)
	if len(got) != 2 {
		t.Fatalf("got %v, want go-build and JetBrains only", got)
	}
	for _, p := range got {
		if b := filepath.Base(p); b != "go-build" && b != "JetBrains" {
			t.Fatalf("unexpected target %s", p)
		}
	}
}

func TestSumDuKB(t *testing.T) {
	if got := sumDuKB("100\t/a\n250\t/b\n"); got != 350 {
		t.Fatalf("got %v, want 350", got)
	}
}
