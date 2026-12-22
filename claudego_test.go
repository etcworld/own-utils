package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWithParallel(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"", 4, "-p=4"},
		{"-p=8 -mod=mod", 4, "-mod=mod -p=4"},
		{"-mod=mod -p=4", 0, "-mod=mod"},
		{"-p=4", 0, ""},
	}
	for _, c := range cases {
		if got := withParallel(c.in, c.n); got != c.want {
			t.Errorf("withParallel(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func readEnv(t *testing.T, path string) (map[string]any, map[string]any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	env, _ := s["env"].(map[string]any)
	return s, env
}

func TestApplyClaudeGoLimitsKeepsOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"model":"x","env":{"FOO":"1","GOFLAGS":"-mod=mod"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := applyClaudeGoLimits(path, true, 4); err != nil || !changed {
		t.Fatalf("enable: changed=%v err=%v", changed, err)
	}
	s, env := readEnv(t, path)
	if s["model"] != "x" || env["FOO"] != "1" || env["GOFLAGS"] != "-mod=mod -p=4" || env["GOMAXPROCS"] != "4" {
		t.Fatalf("after enable: %v", s)
	}
	if changed, _ := applyClaudeGoLimits(path, true, 4); changed {
		t.Fatalf("a second enable must not rewrite the file")
	}
	if _, err := applyClaudeGoLimits(path, false, 4); err != nil {
		t.Fatal(err)
	}
	_, env = readEnv(t, path)
	if env["GOFLAGS"] != "-mod=mod" || env["GOMAXPROCS"] != nil || env["FOO"] != "1" {
		t.Fatalf("after disable: %v", env)
	}
}

func TestApplyClaudeGoLimitsRefusesBrokenJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{broken`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := applyClaudeGoLimits(path, true, 4); err == nil {
		t.Fatal("expected an error")
	}
	if b, _ := os.ReadFile(path); string(b) != `{broken` {
		t.Fatalf("file changed: %q", b)
	}
}

func TestGoLimit(t *testing.T) {
	for ncpu, want := range map[int]int{4: 2, 8: 2, 12: 4, 16: 5} {
		if got := goLimit(ncpu); got != want {
			t.Errorf("goLimit(%d) = %d, want %d", ncpu, got, want)
		}
	}
}
