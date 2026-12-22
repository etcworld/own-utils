package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func cleanupsPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "own-utils", "cleanups.json")
}

func saveCleanups(path string, c CleanupTotals) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp", path)
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// loadCleanups restores the history saved by an earlier run, so restarts and
// updates keep the list and today's total.
func (m *Monitor) loadCleanups(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupFile = path
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var c CleanupTotals
	if json.Unmarshal(b, &c) != nil {
		return
	}
	if len(c.Events) > maxCleanupEvents {
		c.Events = c.Events[:maxCleanupEvents]
	}
	m.cleanups = c
	m.rollCleanupDay(time.Now())
}
