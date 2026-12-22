package main

import "testing"

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.4.0", "0.3.0", true},
		{"v0.10.0", "0.9.9", true},
		{"v1.0.0", "0.99.0", true},
		{"v0.3.0", "0.3.0", false},
		{"v0.2.9", "0.3.0", false},
		{"v0.4.0-rc1", "0.3.0", false},
		{"latest", "0.3.0", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestLatestTag(t *testing.T) {
	out := "aaa\trefs/tags/v0.1.0\nbbb\trefs/tags/v0.10.0\nccc\trefs/tags/v0.9.0\nddd\trefs/tags/nightly\n"
	if got := latestTag(out); got != "v0.10.0" {
		t.Fatalf("latestTag = %q, want v0.10.0", got)
	}
	if got := latestTag(""); got != "" {
		t.Fatalf("empty output should give no tag, got %q", got)
	}
}
