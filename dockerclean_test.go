package main

import (
	"math"
	"testing"
)

func TestReclaimedGB(t *testing.T) {
	out := "Deleted Images:\ndeleted: sha256:abc\n\nTotal reclaimed space: 1.5GB\n"
	if got := reclaimedGB(out); math.Abs(got-1.5e9/gib) > 1e-9 {
		t.Fatalf("got %v", got)
	}
	if got := reclaimedGB("Total reclaimed space: 0B\n"); got != 0 {
		t.Fatalf("got %v, want 0", got)
	}
}

func TestCleanupNeverRemovesTaggedImages(t *testing.T) {
	for _, args := range dockerCleanupCmds {
		for _, a := range args {
			if a == "-a" || a == "--all" {
				t.Fatalf("docker %v would remove tagged images", args)
			}
		}
	}
}
