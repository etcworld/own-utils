package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseWorktreesSkipsMainAndDetached(t *testing.T) {
	out := `worktree /repo
HEAD aaa
branch refs/heads/develop

worktree /repo/.worktrees/AT-1
HEAD bbb
branch refs/heads/feature/AT-1

worktree /repo/.worktrees/detached
HEAD ccc
detached

`
	got := parseWorktrees(out)
	if len(got) != 1 || got[0].path != "/repo/.worktrees/AT-1" || got[0].branch != "feature/AT-1" {
		t.Fatalf("got %+v", got)
	}
}

func TestBranchStatesPrefersOpen(t *testing.T) {
	m := branchStates([]prInfo{
		{Number: 1, State: "MERGED", HeadRefName: "a"},
		{Number: 2, State: "OPEN", HeadRefName: "a"},
		{Number: 3, State: "CLOSED", HeadRefName: "a"},
	})
	if m["a"].State != "OPEN" {
		t.Fatalf("got %+v", m["a"])
	}
}

func TestEvaluateRunawayAndWorktrees(t *testing.T) {
	c := defaultConfig()
	s := Snapshot{
		NCPU: 12,
		Tests: []TestProc{
			{PID: 10, Name: "slow.test", Elapsed: 45 * time.Minute, Session: "AT-1"},
			{PID: 11, Name: "quick.test", Elapsed: time.Minute, RSSGB: 0.2},
		},
		Worktrees: []Worktree{
			{Repo: "~/r", Display: "~/r/.worktrees/a", Branch: "feature/a", PR: 5, State: "MERGED"},
			{Repo: "~/r", Display: "~/r/.worktrees/b", Branch: "feature/b", PR: 6, State: "MERGED", InUse: true},
			{Repo: "~/r", Display: "~/r/.worktrees/c", Branch: "feature/c", PR: 7, State: "CLOSED", Dirty: true},
		},
	}
	var runaway, wt *Alert
	as := evaluate(c, s)
	for i := range as {
		switch as[i].Key {
		case "test-10":
			runaway = &as[i]
		case "test-11":
			t.Fatalf("quick test should not alert")
		case "worktrees":
			wt = &as[i]
		}
	}
	if runaway == nil || !strings.Contains(strings.Join(runaway.Lines, " "), "AT-1") {
		t.Fatalf("runaway alert missing session: %+v", runaway)
	}
	if wt == nil || len(wt.Actions) != 1 || !strings.Contains(wt.Actions[0].Command, "worktree remove ~/r/.worktrees/a") {
		t.Fatalf("worktree alert: %+v", wt)
	}
	if len(wt.Lines) != 1 || !strings.Contains(wt.Lines[0], "feature/c") {
		t.Fatalf("dirty worktree should be a warning line: %+v", wt.Lines)
	}
}
