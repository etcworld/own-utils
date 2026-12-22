package main

import (
	"fmt"
	"log"
	"runtime"
	"sync"
	"time"

	"fyne.io/systray"
)

const (
	nInfo       = 5
	maxAlerts   = 8
	maxSub      = 16
	maxSessions = 25
	maxDirs     = 12
)

type ui struct {
	m         *Monitor
	refreshCh chan struct{}

	mu        sync.Mutex
	info      [nInfo]*systray.MenuItem
	ok        *systray.MenuItem
	alerts    [maxAlerts]*systray.MenuItem
	subs      [maxAlerts][maxSub]*systray.MenuItem
	acts      [maxAlerts][maxSub]*Action
	sessMenu  *systray.MenuItem
	sess      [maxSessions]*systray.MenuItem
	sessAct   [maxSessions]*Action
	dirMenu   *systray.MenuItem
	dirs      [maxDirs]*systray.MenuItem
	cleanMenu *systray.MenuItem
	cleans    [maxCleanupEvents]*systray.MenuItem
	updItem   *systray.MenuItem
}

func runUI(m *Monitor) {
	m.loadCleanups(cleanupsPath())
	systray.Run(func() { newUI(m).start() }, func() {})
}

func newUI(m *Monitor) *ui {
	u := &ui{m: m}
	systray.SetTitle("⏳")
	systray.SetTooltip("own-utils")

	for i := range u.info {
		u.info[i] = systray.AddMenuItem("…", "")
		u.info[i].Disable()
	}
	u.updItem = systray.AddMenuItem("", "")
	u.updItem.Hide()
	go func() {
		for range u.updItem.ClickedCh {
			applyUpdate()
		}
	}()
	systray.AddSeparator()
	u.ok = systray.AddMenuItem(T("✅ Sorun yok", "✅ All good"), "")
	u.ok.Disable()
	for i := range u.alerts {
		u.alerts[i] = systray.AddMenuItem("", "")
		for j := range u.subs[i] {
			it := u.alerts[i].AddSubMenuItem("", "")
			u.subs[i][j] = it
			go func() {
				for range it.ClickedCh {
					u.click(func() *Action { return u.acts[i][j] })
				}
			}()
		}
		u.alerts[i].Hide()
	}

	systray.AddSeparator()
	u.sessMenu = systray.AddMenuItem(T("Claude session'ları", "Claude sessions"), T("Tıkla: kill komutu panoya kopyalanır", "Click: copies the kill command"))
	for i := range u.sess {
		it := u.sessMenu.AddSubMenuItem("", "")
		u.sess[i] = it
		it.Hide()
		go func() {
			for range it.ClickedCh {
				u.click(func() *Action { return u.sessAct[i] })
			}
		}()
	}
	u.dirMenu = systray.AddMenuItem(T("Büyük klasörler", "Large folders"), "")
	for i := range u.dirs {
		u.dirs[i] = u.dirMenu.AddSubMenuItem("", "")
		u.dirs[i].Disable()
		u.dirs[i].Hide()
	}
	u.cleanMenu = systray.AddMenuItem(cleanupMenuTitle(CleanupTotals{}), "")
	for i := range u.cleans {
		u.cleans[i] = u.cleanMenu.AddSubMenuItem("", "")
		u.cleans[i].Disable()
		u.cleans[i].Hide()
	}

	systray.AddSeparator()
	refresh := systray.AddMenuItem(T("Şimdi yenile", "Refresh now"), "")
	copyRep := systray.AddMenuItem(T("Raporu panoya kopyala", "Copy report to clipboard"), "")
	addLanguageMenu(m.cfg.Language)
	addGoLimitsMenu(m, runtime.NumCPU())
	actMon := systray.AddMenuItem(T("Activity Monitor'ü aç", "Open Activity Monitor"), "")
	quit := systray.AddMenuItem(T("Çık", "Quit"), "")
	u.refreshCh = refresh.ClickedCh
	go func() {
		for range copyRep.ClickedCh {
			s, as := u.m.current()
			if err := copyToClipboard(report(s, as)); err == nil {
				notify("own-utils", T("Rapor panoya kopyalandı", "Report copied to clipboard"))
			}
		}
	}()
	go func() {
		for range actMon.ClickedCh {
			perform(activityMonitor())
		}
	}()
	go func() {
		<-quit.ClickedCh
		systray.Quit()
	}()
	return u
}

func (u *ui) click(get func() *Action) {
	u.mu.Lock()
	a := get()
	u.mu.Unlock()
	if a != nil {
		perform(*a)
	}
}

func (u *ui) start() {
	go func() {
		u.render(u.m.tick())
		t := time.NewTicker(time.Duration(u.m.cfg.IntervalSec) * time.Second)
		for {
			select {
			case <-t.C:
			case <-u.refreshCh:
			}
			u.render(u.m.tick())
		}
	}()
	go func() {
		for {
			u.m.refreshBigDirs()
			time.Sleep(20 * time.Minute)
		}
	}()
	if u.m.cfg.GoCacheTrim {
		go u.m.goCacheLoop()
	}
	if u.m.cfg.DockerIdleCleanup {
		go u.m.dockerIdleLoop()
	}
	go u.m.maintenanceLoop()
	if len(u.m.cfg.WorktreeRepos) > 0 {
		go u.m.worktreeLoop()
	}
	if u.m.cfg.ReniceBuilds {
		go u.m.reniceLoop()
	}
	if u.m.cfg.ClaudeGoLimits {
		if _, err := applyClaudeGoLimits(claudeSettingsPath(), true, goLimit(runtime.NumCPU())); err != nil {
			log.Printf("claude go limits: %v", err)
		}
	}
	if u.m.cfg.SpotlightCPUWarn > 0 {
		go u.m.spotlightLoop()
	}
	if u.m.cfg.UpdateCheck {
		go u.m.updateLoop()
	}
}

func (u *ui) render(s Snapshot, as []Alert) {
	u.mu.Lock()
	defer u.mu.Unlock()

	var worst *Alert
	for i := range as {
		if as[i].Level >= Warn && (worst == nil || as[i].Level > worst.Level) {
			worst = &as[i]
		}
	}
	if worst == nil {
		systray.SetTitle("🟢")
	} else {
		systray.SetTitle(fmt.Sprintf("%s %s", worst.Level.Dot(), worst.Short))
	}
	systray.SetTooltip(fmt.Sprintf(T("own-utils v%s · %d uyarı · %s", "own-utils v%s · %d alerts · %s"), appVersion, len(as), s.At.Format("15:04:05")))
	if s.Update.Available() {
		u.updItem.SetTitle(fmt.Sprintf(T("⬆️ %s'a güncelle (şu an v%s)", "⬆️ Update to %s (now v%s)"), s.Update.Latest, appVersion))
		u.updItem.Show()
	} else {
		u.updItem.Hide()
	}

	for i, l := range infoLines(s) {
		if i < nInfo {
			u.info[i].SetTitle(l)
		}
	}
	if len(as) == 0 {
		u.ok.Show()
	} else {
		u.ok.Hide()
	}

	for i := range u.alerts {
		if i >= len(as) {
			u.alerts[i].Hide()
			continue
		}
		a := as[i]
		u.alerts[i].SetTitle(fmt.Sprintf("%s %s", a.Level.Dot(), a.Title))
		u.alerts[i].Show()
		j := 0
		for _, l := range a.Lines {
			if j == maxSub {
				break
			}
			u.subs[i][j].SetTitle(l)
			u.subs[i][j].Disable()
			u.subs[i][j].Show()
			u.acts[i][j] = nil
			j++
		}
		for k := range a.Actions {
			if j == maxSub {
				break
			}
			ac := a.Actions[k]
			prefix := "📋 "
			if ac.Run {
				prefix = "▶ "
			}
			u.subs[i][j].SetTitle(prefix + ac.Label)
			u.subs[i][j].Enable()
			u.subs[i][j].Show()
			u.acts[i][j] = &ac
			j++
		}
		for ; j < maxSub; j++ {
			u.subs[i][j].Hide()
			u.acts[i][j] = nil
		}
	}

	u.sessMenu.SetTitle(fmt.Sprintf(T("Claude session'ları (%d)", "Claude sessions (%d)"), len(s.Sessions)))
	for i := range u.sess {
		if i >= len(s.Sessions) {
			u.sess[i].Hide()
			u.sessAct[i] = nil
			continue
		}
		ka := killAction(s.Sessions[i])
		u.sess[i].SetTitle(sessionLabel(s.Sessions[i]))
		u.sess[i].Show()
		u.sessAct[i] = &ka
	}

	for i := range u.dirs {
		switch {
		case i < len(s.BigDirs):
			u.dirs[i].SetTitle(fmt.Sprintf("%.1f GB  %s", s.BigDirs[i].GB, s.BigDirs[i].Path))
			u.dirs[i].Show()
		case i == 0:
			u.dirs[i].SetTitle(T("ölçülüyor…", "measuring…"))
			u.dirs[i].Show()
		default:
			u.dirs[i].Hide()
		}
	}

	u.cleanMenu.SetTitle(cleanupMenuTitle(s.Cleanups))
	cl := cleanupLines(s.Cleanups, s.At)
	for i := range u.cleans {
		if i < len(cl) {
			u.cleans[i].SetTitle(cl[i])
			u.cleans[i].Show()
		} else {
			u.cleans[i].Hide()
		}
	}
}
