package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Worktree is a linked git worktree whose branch's pull request is already
// merged or closed, so it can probably be removed.
type Worktree struct {
	Repo    string
	Path    string
	Branch  string
	PR      int
	State   string // MERGED or CLOSED
	Dirty   bool   // uncommitted changes
	InUse   bool   // a Claude session runs inside it
	Display string
}

type worktreeEntry struct{ path, branch string }

// parseWorktrees reads `git worktree list --porcelain`, skipping the main
// checkout (the first entry) and detached worktrees.
func parseWorktrees(out string) []worktreeEntry {
	var res []worktreeEntry
	var cur worktreeEntry
	first := true
	flush := func() {
		if cur.path != "" && !first && cur.branch != "" {
			res = append(res, cur)
		}
		if cur.path != "" {
			first = false
		}
		cur = worktreeEntry{}
	}
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "worktree "):
			flush()
			cur.path = strings.TrimPrefix(l, "worktree ")
		case strings.HasPrefix(l, "branch "):
			cur.branch = strings.TrimPrefix(strings.TrimPrefix(l, "branch "), "refs/heads/")
		}
	}
	flush()
	return res
}

type prInfo struct {
	Number      int    `json:"number"`
	State       string `json:"state"`
	HeadRefName string `json:"headRefName"`
}

// branchStates maps each branch to its PR, an open PR winning over closed ones.
func branchStates(prs []prInfo) map[string]prInfo {
	m := map[string]prInfo{}
	for _, p := range prs {
		if cur, ok := m[p.HeadRefName]; ok && cur.State == "OPEN" {
			continue
		}
		m[p.HeadRefName] = p
	}
	return m
}

func findStaleWorktrees(repos []string, sessions []Session) []Worktree {
	home, _ := os.UserHomeDir()
	var res []Worktree
	for _, r := range repos {
		repo := expandHome(r, home)
		out, err := run(15*time.Second, "git", "-C", repo, "worktree", "list", "--porcelain")
		if err != nil {
			log.Printf("worktree list %s: %v", repo, err)
			continue
		}
		entries := parseWorktrees(out)
		if len(entries) == 0 {
			continue
		}
		prOut, err := run(60*time.Second, "gh", "-R", repoSlug(repo), "pr", "list",
			"--author", "@me", "--state", "all", "--limit", "300", "--json", "number,state,headRefName")
		if err != nil {
			log.Printf("gh pr list %s: %v", repo, err)
			continue
		}
		var prs []prInfo
		if json.Unmarshal([]byte(prOut), &prs) != nil {
			continue
		}
		states := branchStates(prs)
		for _, e := range entries {
			pr, ok := states[e.branch]
			if !ok || pr.State == "OPEN" {
				continue
			}
			w := Worktree{Repo: r, Path: e.path, Branch: e.branch, PR: pr.Number, State: pr.State}
			if st, err := run(15*time.Second, "git", "-C", e.path, "status", "--porcelain"); err == nil && strings.TrimSpace(st) != "" {
				w.Dirty = true
			}
			for _, s := range sessions {
				d := expandHome(s.Dir, home)
				if d == e.path || strings.HasPrefix(d, e.path+string(filepath.Separator)) {
					w.InUse = true
				}
			}
			w.Display = e.path
			if strings.HasPrefix(w.Display, home) {
				w.Display = "~" + w.Display[len(home):]
			}
			res = append(res, w)
		}
	}
	return res
}

// repoSlug returns owner/name from the repo's origin remote.
func repoSlug(repo string) string {
	out, err := run(5*time.Second, "git", "-C", repo, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	u := strings.TrimSuffix(strings.TrimSpace(out), ".git")
	if i := strings.Index(u, "github.com"); i >= 0 {
		return strings.TrimLeft(u[i+len("github.com"):], ":/")
	}
	return u
}

func (m *Monitor) worktreeLoop() {
	for {
		s, _ := m.current()
		w := findStaleWorktrees(m.cfg.WorktreeRepos, s.Sessions)
		m.mu.Lock()
		m.worktrees = w
		m.mu.Unlock()
		time.Sleep(time.Duration(m.cfg.WorktreeCheckMin) * time.Minute)
	}
}
