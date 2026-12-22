package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLanguageKeepsOtherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "own-utils", "config.json")
	if err := saveLanguage(path, "en"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"worktree_repos":["~/x"],"language":"en"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := saveLanguage(path, "tr"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got["language"] != "tr" || got["worktree_repos"] == nil {
		t.Fatalf("got %v", got)
	}
}

func TestSaveLanguageRefusesBrokenJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{broken`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := saveLanguage(path, "en"); err == nil {
		t.Fatal("expected an error, the file must not be overwritten")
	}
	if b, _ := os.ReadFile(path); string(b) != `{broken` {
		t.Fatalf("file changed: %q", b)
	}
}
