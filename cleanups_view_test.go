package main

import (
	"strings"
	"testing"
	"time"
)

func TestRecordCleanupKeepsNewestFirstAndCaps(t *testing.T) {
	m := newMonitor(defaultConfig())
	for i := 0; i < maxCleanupEvents+3; i++ {
		m.recordCleanup("gocache", 1)
	}
	m.recordCleanup("docker", 2)
	m.recordCleanup("docker", 0)
	c := m.cleanups
	if len(c.Events) != maxCleanupEvents || c.Events[0].Kind != "docker" {
		t.Fatalf("events = %+v", c.Events)
	}
	if c.GoCache != float64(maxCleanupEvents+3) || c.Docker != 2 {
		t.Fatalf("totals = %+v", c)
	}
}

func TestRollCleanupDayKeepsEvents(t *testing.T) {
	m := newMonitor(defaultConfig())
	m.recordCleanup("workdirs", 1.5)
	m.rollCleanupDay(time.Now().Add(48 * time.Hour))
	if m.cleanups.GoWorkDirs != 0 || len(m.cleanups.Events) != 1 {
		t.Fatalf("after day roll: %+v", m.cleanups)
	}
	lines := cleanupLines(m.cleanups, time.Now().Add(48*time.Hour))
	if len(lines) != 1 || !strings.Contains(lines[0], ".") {
		t.Fatalf("older entry should carry its date: %v", lines)
	}
}

func TestUptimeAlertLevels(t *testing.T) {
	c := defaultConfig()
	if a := uptimeAlert(c, Snapshot{UptimeHours: 10 * 24}); a != nil {
		t.Fatalf("10 days should not alert")
	}
	if a := uptimeAlert(c, Snapshot{UptimeHours: 20 * 24}); a == nil || a.Level != Info {
		t.Fatalf("20 days should be info: %+v", a)
	}
	a := uptimeAlert(c, Snapshot{UptimeHours: 45 * 24})
	if a == nil || a.Level != Warn || a.Cooldown != 24*time.Hour {
		t.Fatalf("45 days should warn once a day: %+v", a)
	}
}
