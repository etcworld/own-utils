package main

import "testing"

func TestParseTopUsesLastSample(t *testing.T) {
	out := `Processes: 900 total
CPU usage: 0.0% user, 0.0% sys, 100.0% idle
PID    MEM   CMPRS
1      10M   1M

Processes: 901 total
CPU usage: 30.5% user, 9.5% sys, 60.0% idle
PID    MEM   CMPRS
42     2G    512M
43     100M  0B
`
	idle, rows := parseTop(out)
	if idle != 60 {
		t.Fatalf("idle = %v, want 60", idle)
	}
	if len(rows) != 2 || rows[0][0] != "42" || rows[0][1] != "2G" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestDockerVMAlertUsesBytesNotPercents(t *testing.T) {
	c := defaultConfig()
	ctrs := []Container{
		{Name: "a", MemPerc: 90, UsedGB: 0.9},
		{Name: "b", MemPerc: 90, UsedGB: 0.9},
	}
	s := Snapshot{NCPU: 8, CPUIdlePct: 80, Docker: DockerInfo{Responsive: true, MemTotalGB: 8, Containers: ctrs}}
	for _, a := range evaluate(c, s) {
		if a.Key == "docker-vm-mem" {
			t.Fatalf("1.8 of 8 GB must not alert: %+v", a)
		}
	}
	s.Docker.MemTotalGB = 1.9
	found := false
	for _, a := range evaluate(c, s) {
		found = found || a.Key == "docker-vm-mem"
	}
	if !found {
		t.Fatalf("1.8 of 1.9 GB should alert")
	}
}

func TestCPUAlertUsesIdleNotLoad(t *testing.T) {
	c := defaultConfig()
	s := Snapshot{NCPU: 12, Load5: 40, CPUIdlePct: 60}
	for _, a := range evaluate(c, s) {
		if a.Key == "cpu" {
			t.Fatalf("high load with 60%% idle must not alert")
		}
	}
	s.CPUIdlePct = 3
	var lvl Level = -1
	for _, a := range evaluate(c, s) {
		if a.Key == "cpu" {
			lvl = a.Level
		}
	}
	if lvl != Crit {
		t.Fatalf("3%% idle should be critical, got %v", lvl)
	}
}
