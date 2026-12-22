package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type diskSample struct {
	at   time.Time
	free float64
}

type alertState struct {
	seen          int
	notifiedAt    time.Time
	notifiedLevel Level
}

type Monitor struct {
	cfg    Config
	silent bool

	mu          sync.Mutex
	snap        Snapshot
	alerts      []Alert
	diskHist    []diskSample
	bigDirs     []DirSize
	state       map[string]*alertState
	worktrees   []Worktree
	cleanups    CleanupTotals
	cleanupFile string // where cleanup history persists; empty keeps it in memory only
	update      UpdateInfo
	spotlight   SpotlightFinding
	prevVM      VMCounters
	prevAt      time.Time
}

func newMonitor(cfg Config) *Monitor {
	return &Monitor{cfg: cfg, state: map[string]*alertState{}}
}

func (m *Monitor) refreshBigDirs() {
	d := measureDirs(m.cfg.BigDirs)
	m.mu.Lock()
	m.bigDirs = d
	m.mu.Unlock()
}

func (m *Monitor) current() (Snapshot, []Alert) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snap, m.alerts
}

func (m *Monitor) tick() (Snapshot, []Alert) {
	s := collect()
	m.mu.Lock()
	s.BigDirs = m.bigDirs
	s.Worktrees = m.worktrees
	m.rollCleanupDay(s.At)
	s.Update = m.update
	s.Spotlight = m.spotlight
	s.Cleanups = m.cleanups
	s.Cleanups.Events = append([]CleanupEvent(nil), m.cleanups.Events...)
	m.diskHist = append(m.diskHist, diskSample{s.At, s.DiskFreeGB})
	for len(m.diskHist) > 0 && s.At.Sub(m.diskHist[0].at) > 3*time.Hour {
		m.diskHist = m.diskHist[1:]
	}
	s.DiskETAHours = m.diskETA(s)
	if !m.prevAt.IsZero() {
		s.Rates = vmRates(m.prevVM, s.VM, s.At.Sub(m.prevAt).Seconds())
	}
	m.prevVM, m.prevAt = s.VM, s.At
	alerts := evaluate(m.cfg, s)
	toNotify := m.updateStates(alerts)
	m.snap, m.alerts = s, alerts
	m.mu.Unlock()
	if !m.silent {
		for _, a := range toNotify {
			body, cmd := strings.Join(a.Lines, " · "), ""
			if len(a.Actions) > 0 {
				body = fmt.Sprintf(T("Öneri: %s", "Suggestion: %s"), a.Actions[0].Label)
				if !a.Actions[0].Run {
					cmd = a.Actions[0].Command
					body = fmt.Sprintf(T("%s (tıkla: komut panoya)", "%s (click: command to clipboard)"), body)
				}
			}
			notifyFull(fmt.Sprintf("%s %s", a.Level.Dot(), a.Title), body, cmd, a.Key)
		}
	}
	return s, alerts
}

// diskETA extrapolates the free-space trend of the last 30+ minutes to the
// critical threshold; it returns -1 when space is not shrinking meaningfully.
func (m *Monitor) diskETA(s Snapshot) float64 {
	for _, old := range m.diskHist {
		age := s.At.Sub(old.at).Hours()
		if age < 0.5 {
			break
		}
		rate := (old.free - s.DiskFreeGB) / age
		if rate < 0.5 {
			return -1
		}
		left := s.DiskFreeGB - m.cfg.DiskCritGB
		if left <= 0 {
			return 0
		}
		return left / rate
	}
	return -1
}

func (m *Monitor) updateStates(alerts []Alert) []Alert {
	cool := time.Duration(m.cfg.NotifyCooldownMin) * time.Minute
	present := map[string]bool{}
	var out []Alert
	for _, a := range alerts {
		present[a.Key] = true
		st := m.state[a.Key]
		if st == nil {
			st = &alertState{}
			m.state[a.Key] = st
		}
		st.seen++
		if a.Level < Warn || st.seen < a.Sustain {
			continue
		}
		wait := cool
		if a.Level == Warn {
			wait = 4 * cool
		}
		if a.Cooldown > 0 {
			wait = a.Cooldown
		}
		if st.notifiedAt.IsZero() || a.Level > st.notifiedLevel || time.Since(st.notifiedAt) >= wait {
			st.notifiedAt, st.notifiedLevel = time.Now(), a.Level
			out = append(out, a)
		}
	}
	for k := range m.state {
		if !present[k] {
			delete(m.state, k)
		}
	}
	return out
}

func asQuote(s string) string {
	return fmt.Sprintf(`"%s"`, strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s))
}

func notify(title, body string) { notifyFull(title, body, "", "") }

func shellQuote(s string) string {
	return fmt.Sprintf("'%s'", strings.ReplaceAll(s, "'", `'\''`))
}

// notifyFull prefers terminal-notifier: a click copies copyOnClick instead of
// opening Script Editor, and group lets a repeat replace the previous banner.
func notifyFull(title, body, copyOnClick, group string) {
	if tn, err := exec.LookPath("terminal-notifier"); err == nil {
		args := []string{"-title", title, "-message", body, "-sound", "Funk"}
		if group != "" {
			args = append(args, "-group", fmt.Sprintf("own-utils.%s", group))
		}
		if copyOnClick != "" {
			args = append(args, "-execute", fmt.Sprintf("printf %%s %s | /usr/bin/pbcopy", shellQuote(copyOnClick)))
		}
		if _, err := run(5*time.Second, tn, args...); err == nil {
			return
		} else {
			log.Printf("terminal-notifier failed, trying osascript: %v", err)
		}
	}
	script := fmt.Sprintf(`display notification %s with title %s sound name "Funk"`, asQuote(body), asQuote(title))
	if _, err := run(5*time.Second, "osascript", "-e", script); err != nil {
		log.Printf("notification failed: %v", err)
	}
}

func copyToClipboard(s string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(s)
	return cmd.Run()
}

func perform(a Action) {
	if a.Run {
		if _, err := run(10*time.Second, "sh", "-c", a.Command); err != nil {
			notify("own-utils", fmt.Sprintf(T("Çalıştırılamadı: %v", "Could not run: %v"), err))
		}
		return
	}
	if err := copyToClipboard(a.Command); err != nil {
		notify("own-utils", fmt.Sprintf(T("Panoya kopyalanamadı: %v", "Could not copy to clipboard: %v"), err))
		return
	}
	notify(T("Panoya kopyalandı, terminale yapıştır", "Copied to clipboard, paste it in a terminal"), a.Command)
}

func infoLines(s Snapshot) []string {
	disk := fmt.Sprintf(T("Disk: %.0f GB boş / %.0f GB", "Disk: %.0f GB free / %.0f GB"), s.DiskFreeGB, s.DiskTotalGB)
	if s.DiskETAHours >= 0 {
		disk = fmt.Sprintf(T("%s · ~%.0f saatte kritik", "%s · critical in ~%.0f h"), disk, s.DiskETAHours)
	}
	docker := T("Docker: kapalı", "Docker: off")
	switch {
	case s.Docker.Responsive:
		docker = fmt.Sprintf(T("Docker: %d container · %.1f GB geri kazanılabilir", "Docker: %d containers · %.1f GB reclaimable"), len(s.Docker.Containers), s.Docker.TotalReclaim)
	case s.Docker.AppRunning:
		docker = T("Docker: yanıt vermiyor", "Docker: not responding")
	}
	clRSS, clProcs := claudeTotals(s)
	ram := fmt.Sprintf(T("RAM: %%%d boş / %.0f GB · sıkıştırılmış %.0f GB · swap %.1f GB", "RAM: %d%% free / %.0f GB · compressed %.0f GB · swap %.1f GB"),
		s.MemFreePct, s.MemTotalGB, s.VM.GB(s.VM.CompressorOccupied), s.SwapUsedGB)
	if s.Rates.Valid {
		ram = fmt.Sprintf(T("%s · sıkıştırma %.0f MB/sn · swap yazma %.1f MB/sn", "%s · compressing %.0f MB/s · swap-out %.1f MB/s"), ram, s.Rates.CompressMBps, s.Rates.SwapOutMBps)
	}
	cpu := fmt.Sprintf(T("CPU: yük %.1f (5dk %.1f) / %d çekirdek", "CPU: load %.1f (5m %.1f) / %d cores"), s.Load1, s.Load5, s.NCPU)
	if s.CPUIdlePct >= 0 {
		cpu = fmt.Sprintf(T("CPU: %%%.0f kullanımda · yük %.1f / %d çekirdek", "CPU: %.0f%% in use · load %.1f / %d cores"), 100-s.CPUIdlePct, s.Load1, s.NCPU)
	}
	return []string{
		ram,
		cpu,
		disk,
		docker,
		fmt.Sprintf(T("Claude: %d session · %.1f GB · %d süreç", "Claude: %d sessions · %.1f GB · %d procs"), len(s.Sessions), gbKB(clRSS), clProcs),
	}
}

func report(s Snapshot, as []Alert) string {
	var b strings.Builder
	fmt.Fprintf(&b, "own-utils · %s\n\n", s.At.Format("2006-01-02 15:04:05"))
	for _, l := range infoLines(s) {
		fmt.Fprintf(&b, "%s\n", l)
	}
	b.WriteString(T("\nUyarılar:\n", "\nAlerts:\n"))
	if len(as) == 0 {
		b.WriteString(T("  yok\n", "  none\n"))
	}
	for _, a := range as {
		fmt.Fprintf(&b, "%s %s\n", a.Level.Dot(), a.Title)
		for _, l := range a.Lines {
			fmt.Fprintf(&b, "    · %s\n", l)
		}
		for _, ac := range a.Actions {
			fmt.Fprintf(&b, "    → %s\n      $ %s\n", ac.Label, ac.Command)
		}
	}
	b.WriteString(T("\nEn çok bellek (Activity Monitor ölçüsü):\n", "\nTop memory (Activity Monitor footprint):\n"))
	for _, l := range footprintLines(s, 8, false) {
		fmt.Fprintf(&b, "  %s\n", l)
	}
	b.WriteString(T("\nEn çok CPU:\n", "\nTop CPU:\n"))
	for _, l := range appLines(s.TopCPU, 6, false) {
		fmt.Fprintf(&b, "  %s\n", l)
	}
	fmt.Fprintf(&b, T("\nClaude session'ları (%d):\n", "\nClaude sessions (%d):\n"), len(s.Sessions))
	for _, ss := range s.Sessions {
		fmt.Fprintf(&b, "  %s\n", sessionLabel(ss))
	}
	if len(s.BigDirs) > 0 {
		b.WriteString(T("\nBüyük klasörler:\n", "\nLarge folders:\n"))
		for _, d := range s.BigDirs {
			fmt.Fprintf(&b, "  %6.1f GB  %s\n", d.GB, d.Path)
		}
	}
	if len(s.Tests) > 0 {
		b.WriteString(T("\nÇalışan testler:\n", "\nRunning tests:\n"))
		for _, t := range s.Tests {
			fmt.Fprintf(&b, "  %s · %s · %.1f GB · session %s · PID %d\n", t.Name, humanAge(t.Elapsed), t.RSSGB, t.Session, t.PID)
		}
	}
	fmt.Fprintf(&b, "\n%s:\n", cleanupMenuTitle(s.Cleanups))
	for _, l := range cleanupLines(s.Cleanups, s.At) {
		fmt.Fprintf(&b, "  %s\n", l)
	}
	for _, e := range s.Errors {
		fmt.Fprintf(&b, T("\nhata: %s\n", "\nerror: %s\n"), e)
	}
	return b.String()
}

// goCacheLoop trims hourly, every 10 minutes below the disk warning level, and
// to half the cap below the critical level.
func (m *Monitor) goCacheLoop() {
	home, _ := os.UserHomeDir()
	dir := expandHome(m.cfg.GoCacheDir, home)
	protect := time.Duration(m.cfg.GoCacheProtectH * float64(time.Hour))
	var last time.Time
	for {
		s, _ := m.current()
		low := s.DiskTotalGB > 0 && s.DiskFreeGB < m.cfg.DiskWarnGB
		if last.IsZero() || time.Since(last) >= time.Hour || low {
			capGB := m.cfg.GoCacheMaxGB
			if s.DiskTotalGB > 0 && s.DiskFreeGB < m.cfg.DiskCritGB {
				capGB /= 2
			}
			res, err := trimGoCache(dir, capGB, protect)
			last = time.Now()
			switch {
			case err != nil:
				log.Printf("go cache trim: %v", err)
			case res.Deleted > 0:
				log.Printf("go cache trim: %.1f GB -> %.1f GB, %d files", res.BeforeGB, res.AfterGB, res.Deleted)
				m.recordCleanup("gocache", res.BeforeGB-res.AfterGB)
				if freed := res.BeforeGB - res.AfterGB; freed >= 1 {
					notify(T("🧹 Go build cache temizlendi", "🧹 Go build cache cleaned"), fmt.Sprintf(T("%.1f GB boşaldı (%.0f GB → %.0f GB)", "%.1f GB freed (%.0f GB → %.0f GB)"), freed, res.BeforeGB, res.AfterGB))
				}
			}
		}
		time.Sleep(10 * time.Minute)
	}
}

// rollCleanupDay resets the daily totals at midnight; callers hold m.mu.
func (m *Monitor) rollCleanupDay(now time.Time) {
	if day := now.Format(time.DateOnly); m.cleanups.Day != day {
		m.cleanups = CleanupTotals{Day: day, Events: m.cleanups.Events}
	}
}

const maxCleanupEvents = 10

// recordCleanup adds freed space to today's total for kind: gocache, workdirs or docker.
func (m *Monitor) recordCleanup(kind string, gb float64) {
	if gb <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	m.rollCleanupDay(now)
	ev := append([]CleanupEvent{{At: now, Kind: kind, GB: gb}}, m.cleanups.Events...)
	if len(ev) > maxCleanupEvents {
		ev = ev[:maxCleanupEvents]
	}
	m.cleanups.Events = ev
	switch kind {
	case "gocache":
		m.cleanups.GoCache += gb
	case "workdirs":
		m.cleanups.GoWorkDirs += gb
	case "docker":
		m.cleanups.Docker += gb
	}
	if m.cleanupFile != "" {
		if err := saveCleanups(m.cleanupFile, m.cleanups); err != nil {
			log.Printf("save cleanups: %v", err)
		}
	}
}
