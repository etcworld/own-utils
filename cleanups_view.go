package main

import (
	"fmt"
	"time"
)

func cleanupKindLabel(kind string) string {
	switch kind {
	case "gocache":
		return "Go build cache"
	case "workdirs":
		return T("Yarım kalmış Go build klasörleri", "Leftover Go work dirs")
	case "docker":
		return "Docker"
	}
	return kind
}

func cleanupMenuTitle(c CleanupTotals) string {
	return fmt.Sprintf(T("🧹 Son temizlikler · bugün %.1f GB", "🧹 Recent cleanups · %.1f GB today"), c.GoCache+c.GoWorkDirs+c.Docker)
}

// cleanupLines lists the recent cleanups, newest first; an older day's entry
// carries its date.
func cleanupLines(c CleanupTotals, now time.Time) []string {
	if len(c.Events) == 0 {
		return []string{T("Bu açılıştan beri henüz temizlik yok", "No cleanup since the app started")}
	}
	today := now.Format(time.DateOnly)
	var out []string
	for _, e := range c.Events {
		when := e.At.Format("15:04")
		if e.At.Format(time.DateOnly) != today {
			when = e.At.Format("02.01 15:04")
		}
		out = append(out, fmt.Sprintf("%s · %s · %.1f GB", when, cleanupKindLabel(e.Kind), e.GB))
	}
	return out
}

// uptimeAlert reminds to restart: long uptimes let fseventsd and Spotlight
// grow and leave updates that need a restart pending.
func uptimeAlert(c Config, s Snapshot) *Alert {
	days := s.UptimeHours / 24
	if c.UptimeInfoDays <= 0 || days < c.UptimeInfoDays {
		return nil
	}
	a := &Alert{Key: "uptime", Level: Info, Short: fmt.Sprintf(T("%.0f gün", "%.0f days"), days),
		Title: fmt.Sprintf(T("Bilgisayar %.0f gündür yeniden başlatılmadı", "No restart for %.0f days"), days),
		Lines: []string{
			T("Uzun açık kalınca fseventsd ve Spotlight şişer, bekleyen güncellemeler uygulanmaz",
				"Long uptimes let fseventsd and Spotlight grow and keep pending updates from applying"),
			fmt.Sprintf(T("Bilgi %.0f günde, uyarı %.0f günde; uyarı günde en fazla bir kez bildirilir",
				"Info after %.0f days, warning after %.0f; the warning notifies at most once a day"), c.UptimeInfoDays, c.UptimeWarnDays),
		},
		Cooldown: 24 * time.Hour}
	if c.UptimeWarnDays > 0 && days >= c.UptimeWarnDays {
		a.Level = Warn
	}
	return a
}
