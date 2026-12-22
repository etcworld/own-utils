package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Level int

const (
	Info Level = iota
	Warn
	Crit
)

func (l Level) Dot() string {
	switch l {
	case Crit:
		return "🔴"
	case Warn:
		return "🟡"
	default:
		return "🔵"
	}
}

// Action is a suggested fix. Run actions are harmless (opening an app) and
// execute on click; every other command is only copied to the clipboard.
type Action struct {
	Label   string
	Command string
	Run     bool
}

type Alert struct {
	Key      string
	Short    string
	Title    string
	Level    Level
	Lines    []string
	Actions  []Action
	Sustain  int           // consecutive samples before a notification
	Cooldown time.Duration // overrides the notification cooldown when set
}

func gbKB(kb int64) float64 { return float64(kb) / (1 << 20) }

func humanAge(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf(T("%dg", "%dd"), int(d.Hours()/24))
	case d >= time.Hour:
		return fmt.Sprintf(T("%dsa", "%dh"), int(d.Hours()))
	default:
		return fmt.Sprintf(T("%ddk", "%dm"), int(d.Minutes()))
	}
}

func shortDir(d string) string {
	if d == "" {
		return "?"
	}
	parts := strings.Split(d, string(filepath.Separator))
	if len(parts) > 3 {
		return "…/" + strings.Join(parts[len(parts)-3:], "/")
	}
	return d
}

// isIdle trusts Claude Code's own status when its session file exists.
func isIdle(s Session) bool {
	if s.Status != "" {
		return s.Status == "idle"
	}
	return s.TreeCPU < 1
}

// idleFor is how long the session has gone without activity.
func idleFor(s Session) time.Duration {
	if !s.LastActive.IsZero() {
		return time.Since(s.LastActive)
	}
	return s.Age
}

func displayName(s Session) string {
	if s.Name != "" {
		return s.Name
	}
	return shortDir(s.Dir)
}

func sessionLabel(s Session) string {
	state := "⚙️ "
	if isIdle(s) {
		state = fmt.Sprintf(T("💤 %s boşta · ", "💤 idle %s · "), humanAge(idleFor(s)))
	}
	return fmt.Sprintf(T("%s · %s%.1f GB · %d süreç · %s · PID %d", "%s · %s%.1f GB · %d procs · %s · PID %d"),
		displayName(s), state, gbKB(s.TreeRSSKB), s.NProcs, shortDir(s.Dir), s.PID)
}

func killAction(s Session) Action {
	state := T("çalışıyor", "running")
	if isIdle(s) {
		state = fmt.Sprintf(T("%s boşta", "idle %s"), humanAge(idleFor(s)))
	}
	return Action{
		Label:   fmt.Sprintf(T("Kapat: %s · %s · %.1f GB", "Close: %s · %s · %.1f GB"), displayName(s), state, gbKB(s.TreeRSSKB)),
		Command: fmt.Sprintf("kill %d", s.PID),
	}
}

// killCandidates prefers idle sessions, oldest first, then the biggest busy ones.
func killCandidates(ss []Session, n int) []Action {
	idle, busy := []Session{}, []Session{}
	for _, s := range ss {
		if isIdle(s) {
			idle = append(idle, s)
		} else {
			busy = append(busy, s)
		}
	}
	sort.Slice(idle, func(i, j int) bool { return idleFor(idle[i]) > idleFor(idle[j]) })
	sort.Slice(busy, func(i, j int) bool { return busy[i].TreeRSSKB > busy[j].TreeRSSKB })
	var out []Action
	for _, s := range append(idle, busy...) {
		if len(out) == n {
			break
		}
		out = append(out, killAction(s))
	}
	return out
}

func appLines(apps []AppUsage, n int, byMem bool) []string {
	var out []string
	for i, a := range apps {
		if i == n {
			break
		}
		if byMem {
			out = append(out, fmt.Sprintf(T("%s: %.1f GB (%d süreç)", "%s: %.1f GB (%d procs)"), a.Name, gbKB(a.RSSKB), a.Count))
		} else {
			out = append(out, fmt.Sprintf(T("%s: %%%.0f CPU (%d süreç)", "%s: %.0f%% CPU (%d procs)"), a.Name, a.CPU, a.Count))
		}
	}
	return out
}

func claudeTotals(s Snapshot) (rssKB int64, procs int) {
	for _, ss := range s.Sessions {
		rssKB += ss.TreeRSSKB
		procs += ss.NProcs
	}
	return rssKB, procs
}

func activityMonitor() Action {
	return Action{Label: T("Activity Monitor'ü aç", "Open Activity Monitor"), Command: `open -a "Activity Monitor"`, Run: true}
}

func dirGB(s Snapshot, path string) float64 {
	for _, d := range s.BigDirs {
		if d.Path == path {
			return d.GB
		}
	}
	return 0
}

func diskActions(s Snapshot) []Action {
	var out []Action
	if s.Docker.TotalReclaim >= 1 {
		out = append(out, Action{
			Label:   fmt.Sprintf(T("Docker: etiketsiz imaj, durmuş container ve build cache sil (~%.1f GB geri kazanılabilir)", "Docker: remove dangling images, stopped containers and build cache (~%.1f GB reclaimable)"), s.Docker.TotalReclaim),
			Command: "docker container prune -f && docker image prune -f && docker builder prune -f",
		})
	}
	if gb := dirGB(s, "~/Library/Caches/go-build"); gb >= 5 {
		out = append(out, Action{Label: fmt.Sprintf(T("Go build cache temizle (%.1f GB)", "Clean Go build cache (%.1f GB)"), gb), Command: "go clean -cache"})
	}
	if gb := dirGB(s, "~/.claude/projects"); gb >= 3 {
		out = append(out, Action{Label: fmt.Sprintf(T("Eski Claude transcript'lerini incele (%.1f GB)", "Review old Claude transcripts (%.1f GB)"), gb), Command: "open ~/.claude/projects", Run: true})
	}
	if gb := dirGB(s, "~/go/pkg/mod"); gb >= 15 {
		out = append(out, Action{Label: fmt.Sprintf(T("Go module cache temizle (%.1f GB, sonra yeniden iner)", "Clean Go module cache (%.1f GB, re-downloaded later)"), gb), Command: "go clean -modcache"})
	}
	if gb := dirGB(s, "~/Library/Caches"); gb >= 15 {
		out = append(out, Action{Label: fmt.Sprintf(T("~/Library/Caches'e bak (%.1f GB)", "Inspect ~/Library/Caches (%.1f GB)"), gb), Command: "open ~/Library/Caches", Run: true})
	}
	return out
}

func evaluate(c Config, s Snapshot) []Alert {
	var as []Alert
	add := func(a Alert) {
		if a.Sustain == 0 {
			a.Sustain = 1
		}
		as = append(as, a)
	}
	clRSS, clProcs := claudeTotals(s)
	claudeLine := fmt.Sprintf(T("Claude session'ları toplam: %.1f GB, %d süreç", "Claude sessions total: %.1f GB, %d procs"), gbKB(clRSS), clProcs)

	if s.MemFreePct > 0 && s.MemFreePct < c.MemFreeWarnPct {
		lvl := Warn
		if s.MemFreePct < c.MemFreeCritPct {
			lvl = Crit
		}
		a := Alert{Key: "mem", Level: lvl, Sustain: 2,
			Short: fmt.Sprintf(T("RAM %%%d", "RAM %d%%"), s.MemFreePct),
			Title: fmt.Sprintf(T("RAM azalıyor: %%%d boş", "RAM low: %d%% free"), s.MemFreePct)}
		a.Lines = append(footprintLines(s, 4, false), claudeLine)
		a.Actions = memActions(c, s)
		add(a)
	}

	// The amount of swap only records past pressure; pages stay there until
	// touched. Active swap-out traffic is what slows the machine down now.
	if r := s.Rates; r.Valid && r.SwapOutMBps >= c.SwapOutWarnMBps {
		lvl := Warn
		if r.SwapOutMBps >= c.SwapOutCritMBps {
			lvl = Crit
		}
		a := Alert{Key: "swap", Level: lvl, Sustain: 2,
			Short: fmt.Sprintf("swap %.0fMB/s", r.SwapOutMBps),
			Title: fmt.Sprintf(T("Bellek diske yazılıyor: %.1f MB/sn (swap %.1f GB)", "Memory swapping to disk: %.1f MB/s (swap %.1f GB)"), r.SwapOutMBps, s.SwapUsedGB)}
		a.Lines = append(footprintLines(s, 4, false), claudeLine)
		a.Actions = memActions(c, s)
		add(a)
	}

	if r := s.Rates; r.Valid && r.CompressMBps >= c.CompressWarnMBps {
		lvl := Warn
		if r.CompressMBps >= c.CompressCritMBps {
			lvl = Crit
		}
		a := Alert{Key: "compress", Level: lvl, Sustain: 3,
			Short: fmt.Sprintf(T("sıkıştırma %.1fG/s", "compress %.1fG/s"), r.CompressMBps/1024),
			Title: fmt.Sprintf(T("Bellek sıkıştırma yoğun: %.0f MB/sn, sıkıştırılmış %.0f GB RAM tutuyor", "Heavy memory compression: %.0f MB/s, compressed memory holds %.0f GB RAM"),
				r.CompressMBps, s.VM.GB(s.VM.CompressorOccupied))}
		a.Lines = footprintLines(s, 5, true)
		a.Actions = memActions(c, s)
		add(a)
	}

	if vm := dockerVM(s); vm != nil && s.Docker.Responsive && len(s.Docker.Containers) == 0 && vm.MemGB >= c.DockerIdleVMGB {
		add(Alert{Key: "docker-idle-vm", Level: Warn, Sustain: 2, Short: T("Docker boşta", "Docker idle"),
			Title: fmt.Sprintf(T("Docker'da container yok ama VM %.0f GB RAM tutuyor", "No Docker containers, but the VM holds %.0f GB RAM"), vm.MemGB),
			Lines: []string{
				fmt.Sprintf(T("VM bellek %.1f GB, sıkıştırılmış %.1f GB", "VM memory %.1f GB, compressed %.1f GB"), vm.MemGB, vm.CmprGB),
				T("Kalıcı çözüm: Docker Desktop › Settings › Resources: bellek limitini düşür, Resource Saver'ı aç", "Lasting fix: Docker Desktop › Settings › Resources: lower the memory limit, turn on Resource Saver"),
			},
			Actions: []Action{dockerRestart(false), {Label: T("Docker Desktop'ı aç", "Open Docker Desktop"), Command: "open -a Docker", Run: true}}})
	}

	if fs := findFootprint(s, "fseventsd"); fs != nil && fs.MemGB >= c.FseventsdWarnGB {
		add(Alert{Key: "fseventsd", Level: Warn, Sustain: 2, Short: "fseventsd",
			Title: fmt.Sprintf(T("fseventsd anormal büyük: %.1f GB (normali birkaç yüz MB)", "fseventsd abnormally large: %.1f GB (normally a few hundred MB)"), fs.MemGB),
			Lines: []string{
				fmt.Sprintf(T("CPU %%%.0f · sıkıştırılmış %.1f GB", "CPU %.0f%% · compressed %.1f GB"), fs.CPU, fs.CmprGB),
				T("Çok sayıda worktree ve paralel build dosya olayı üretiyor", "Many worktrees and parallel builds generate file events"),
				fmt.Sprintf(T("Makine %.0f gündür açık; yeniden başlatma en temiz çözüm", "Up for %.0f days; a restart is the cleanest fix"), s.UptimeHours/24),
			},
			Actions: []Action{{Label: T("fseventsd'yi yeniden başlat (sistem otomatik açar)", "Restart fseventsd (the system relaunches it)"), Command: "sudo killall fseventsd"}}})
	}

	// Load average also counts threads waiting on disk and network, so it reads
	// high while cores sit idle; the alert uses measured CPU idle time instead.
	if s.CPUIdlePct >= 0 && s.CPUIdlePct < c.CPUIdleWarnPct {
		lvl := Warn
		if s.CPUIdlePct < c.CPUIdleCritPct {
			lvl = Crit
		}
		used := 100 - s.CPUIdlePct
		a := Alert{Key: "cpu", Level: lvl, Sustain: 3,
			Short: fmt.Sprintf("CPU %.0f%%", used),
			Title: fmt.Sprintf(T("CPU dolu: %%%.0f kullanımda (%d çekirdek)", "CPU busy: %.0f%% in use (%d cores)"), used, s.NCPU)}
		a.Lines = append(appLines(s.TopCPU, 4, false),
			fmt.Sprintf(T("Yük ortalaması %.1f (5dk %.1f)", "Load average %.1f (5m %.1f)"), s.Load1, s.Load5))
		busy := append([]Session(nil), s.Sessions...)
		sort.Slice(busy, func(i, j int) bool { return busy[i].TreeCPU > busy[j].TreeCPU })
		for i, ss := range busy {
			if i == 2 || ss.TreeCPU < 50 {
				break
			}
			ka := killAction(ss)
			ka.Label = fmt.Sprintf(T("%s (%%%.0f CPU)", "%s (%.0f%% CPU)"), ka.Label, ss.TreeCPU)
			a.Actions = append(a.Actions, ka)
		}
		a.Actions = append(a.Actions, activityMonitor())
		add(a)
	}

	if s.DiskTotalGB > 0 {
		lvl, title, short := Level(-1), "", ""
		if s.DiskFreeGB < c.DiskWarnGB {
			lvl, title, short = Warn, fmt.Sprintf(T("Disk azalıyor: %.0f GB boş", "Disk low: %.0f GB free"), s.DiskFreeGB), fmt.Sprintf("disk %.0fG", s.DiskFreeGB)
			if s.DiskFreeGB < c.DiskCritGB {
				lvl = Crit
			}
		}
		if s.DiskETAHours >= 0 && s.DiskETAHours < c.DiskETAWarnHours && lvl < Warn {
			lvl, short = Warn, fmt.Sprintf(T("disk ~%.0fsa", "disk ~%.0fh"), s.DiskETAHours)
			title = fmt.Sprintf(T("Disk hızla doluyor: ~%.0f saatte %.0f GB altına iner", "Disk filling fast: ~%.0f h until under %.0f GB"), s.DiskETAHours, c.DiskCritGB)
		}
		if lvl >= Warn {
			a := Alert{Key: "disk", Level: lvl, Title: title, Short: short, Sustain: 2}
			for i, d := range s.BigDirs {
				if i == 4 {
					break
				}
				a.Lines = append(a.Lines, fmt.Sprintf("%s: %.1f GB", d.Path, d.GB))
			}
			if s.Docker.TotalReclaim > 0 {
				a.Lines = append(a.Lines, fmt.Sprintf(T("Docker geri kazanılabilir: %.1f GB", "Docker reclaimable: %.1f GB"), s.Docker.TotalReclaim))
			}
			a.Actions = diskActions(s)
			add(a)
		}
	}

	d := s.Docker
	if d.AppRunning && !d.Responsive {
		add(Alert{Key: "docker-down", Level: Crit, Sustain: 3, Short: "Docker",
			Title: T("Docker yanıt vermiyor", "Docker is not responding"),
			Lines: []string{d.Err},
			Actions: []Action{{
				Label:   T("Docker Desktop'ı yeniden başlat (çalışan container'lar durur)", "Restart Docker Desktop (running containers stop)"),
				Command: `osascript -e 'quit app "Docker"'; sleep 8; open -a Docker`,
			}}})
	}
	if d.Responsive {
		var usedGB float64
		for _, ct := range d.Containers {
			usedGB += ct.UsedGB
			if ct.MemPerc >= c.DockerCtrMemPct {
				add(Alert{Key: "docker-ctr-" + ct.Name, Level: Warn, Sustain: 2, Short: "container",
					Title: fmt.Sprintf(T("Container %s bellek limitinin %%%.0f'ini kullanıyor", "Container %s uses %.0f%% of its memory limit"), ct.Name, ct.MemPerc),
					Lines: []string{ct.MemUsage},
					Actions: []Action{
						{Label: "docker stats", Command: "docker stats"},
						{Label: T("Container'ı yeniden başlat", "Restart container"), Command: "docker restart " + ct.Name},
					}})
			}
		}
		if pct := usedGB / d.MemTotalGB * 100; d.MemTotalGB > 0 && pct >= 90 {
			a := Alert{Key: "docker-vm-mem", Level: Warn, Sustain: 2, Short: "Docker RAM",
				Title: fmt.Sprintf(T("Docker VM belleği dolu: %%%.0f (%.1f / %.0f GB)", "Docker VM memory full: %.0f%% (%.1f / %.0f GB)"), pct, usedGB, d.MemTotalGB)}
			top := append([]Container(nil), d.Containers...)
			sort.Slice(top, func(i, j int) bool { return top[i].UsedGB > top[j].UsedGB })
			for i, ct := range top {
				if i == 5 {
					a.Lines = append(a.Lines, fmt.Sprintf(T("… ve %d container daha", "… and %d more containers"), len(top)-5))
					break
				}
				a.Lines = append(a.Lines, fmt.Sprintf("%s: %.2f GB", ct.Name, ct.UsedGB))
			}
			a.Actions = []Action{{Label: T("Çalışan container'ları listele", "List running containers"), Command: "docker ps"}}
			add(a)
		}
		if d.TotalReclaim >= c.DockerReclaimGB {
			a := Alert{Key: "docker-reclaim", Level: Info, Short: "Docker",
				Title: fmt.Sprintf(T("Docker'da %.1f GB geri kazanılabilir", "%.1f GB reclaimable in Docker"), d.TotalReclaim)}
			for k, v := range d.ReclaimGB {
				if v > 0.1 {
					a.Lines = append(a.Lines, fmt.Sprintf("%s: %.1f GB", k, v))
				}
			}
			sort.Strings(a.Lines)
			a.Actions = diskActions(Snapshot{Docker: d})
			add(a)
		}
	}

	if len(s.Sessions) > c.SessionsWarn {
		add(Alert{Key: "sessions", Level: Warn, Sustain: 2,
			Short: fmt.Sprintf("%d session", len(s.Sessions)),
			Title: fmt.Sprintf(T("%d paralel Claude session açık", "%d parallel Claude sessions open"), len(s.Sessions)),
			Lines: []string{claudeLine}, Actions: killCandidates(s.Sessions, 4)})
	}
	for _, ss := range s.Sessions {
		if gbKB(ss.TreeRSSKB) >= c.SessionTreeWarnGB {
			add(Alert{Key: fmt.Sprintf("sess-big-%d", ss.PID), Level: Warn, Sustain: 2,
				Short: displayName(ss),
				Title: fmt.Sprintf(T("Session '%s' %.1f GB kullanıyor", "Session '%s' uses %.1f GB"), displayName(ss), gbKB(ss.TreeRSSKB)),
				Lines: []string{fmt.Sprintf(T("%s · %d süreç · PID %d", "%s · %d procs · PID %d"), shortDir(ss.Dir), ss.NProcs, ss.PID)},
				Actions: []Action{
					{Label: T("Alt süreçleri listele", "List child processes"), Command: fmt.Sprintf("pgrep -lP %d", ss.PID)},
					killAction(ss),
				}})
		}
	}
	var stale []Session
	for _, ss := range s.Sessions {
		if isIdle(ss) && idleFor(ss).Hours() >= c.SessionStaleHours {
			stale = append(stale, ss)
		}
	}
	if len(stale) > 0 {
		sort.Slice(stale, func(i, j int) bool { return idleFor(stale[i]) > idleFor(stale[j]) })
		var rss int64
		a := Alert{Key: "stale", Level: Info, Short: T("eski session", "old sessions")}
		for i, ss := range stale {
			rss += ss.TreeRSSKB
			if i < 6 {
				a.Actions = append(a.Actions, killAction(ss))
			}
		}
		a.Title = fmt.Sprintf(T("%d session %.0f saatten uzun süredir boşta (%.1f GB)", "%d sessions idle for over %.0f hours (%.1f GB)"), len(stale), c.SessionStaleHours, gbKB(rss))
		add(a)
	}

	for _, t := range s.Tests {
		long := t.Elapsed >= time.Duration(c.RunawayTestMin)*time.Minute
		big := t.RSSGB >= c.RunawayTestGB
		if !long && !big {
			continue
		}
		why := fmt.Sprintf(T("%s çalışıyor", "running %s"), humanAge(t.Elapsed))
		if big {
			why = fmt.Sprintf("%s · %.1f GB RAM", why, t.RSSGB)
		}
		add(Alert{Key: fmt.Sprintf("test-%d", t.PID), Level: Warn, Sustain: 2, Short: t.Name,
			Title: fmt.Sprintf(T("Kaçak test: %s (%s)", "Runaway test: %s (%s)"), t.Name, why),
			Lines: []string{
				fmt.Sprintf("Session: %s", t.Session),
				fmt.Sprintf("CPU %%%.0f · PID %d", t.CPU, t.PID),
				T("Takılmış olabilir; session'a bak, gerekiyorsa testi durdur", "It may be stuck; check the session and stop the test if needed"),
			},
			Actions: []Action{{Label: fmt.Sprintf(T("Testi durdur (PID %d)", "Stop test (PID %d)"), t.PID), Command: fmt.Sprintf("kill %d", t.PID)}}})
	}

	var removable []Worktree
	for _, w := range s.Worktrees {
		if !w.InUse {
			removable = append(removable, w)
		}
	}
	if len(removable) > 0 {
		a := Alert{Key: "worktrees", Level: Info, Short: "worktree",
			Title: fmt.Sprintf(T("%d worktree'nin PR'ı kapanmış, silinebilir", "%d worktrees have closed PRs and can be removed"), len(removable))}
		for _, w := range removable {
			state := T("merge edildi", "merged")
			if w.State == "CLOSED" {
				state = T("kapatıldı", "closed")
			}
			if w.Dirty {
				a.Lines = append(a.Lines, fmt.Sprintf(T("⚠️ %s: commit edilmemiş değişiklik var (PR #%d %s)", "⚠️ %s: uncommitted changes (PR #%d %s)"), w.Branch, w.PR, state))
				continue
			}
			a.Actions = append(a.Actions, Action{
				Label:   fmt.Sprintf(T("Sil: %s (PR #%d %s)", "Remove: %s (PR #%d %s)"), w.Branch, w.PR, state),
				Command: fmt.Sprintf("git -C %s worktree remove %s", w.Repo, w.Display),
			})
		}
		add(a)
	}

	if sp := spotlightAlert(c, s); sp != nil {
		add(*sp)
	}
	if u := uptimeAlert(c, s); u != nil {
		add(*u)
	}

	sort.SliceStable(as, func(i, j int) bool { return as[i].Level > as[j].Level })
	return as
}

// bigKillCandidates suggests the sessions whose process trees hold the most memory.
func bigKillCandidates(ss []Session, n int) []Action {
	var out []Action
	for _, s := range ss { // already sorted by tree RSS
		if len(out) == n {
			break
		}
		out = append(out, killAction(s))
	}
	return out
}

func findFootprint(s Snapshot, name string) *Footprint {
	for i := range s.Footprints {
		if s.Footprints[i].Name == name {
			return &s.Footprints[i]
		}
	}
	return nil
}

func dockerVM(s Snapshot) *Footprint {
	if !s.Docker.AppRunning {
		return nil
	}
	return findFootprint(s, "com.apple.Virtualization.VirtualMachine")
}

func displayProc(name string) string {
	if name == "com.apple.Virtualization.VirtualMachine" {
		return "Docker VM"
	}
	return name
}

// footprintLines lists the processes holding the most memory, or the most
// compressed memory when byCompressed is set.
func footprintLines(s Snapshot, n int, byCompressed bool) []string {
	fps := append([]Footprint(nil), s.Footprints...)
	if byCompressed {
		sort.Slice(fps, func(i, j int) bool { return fps[i].CmprGB > fps[j].CmprGB })
	}
	var out []string
	for i, f := range fps {
		if i == n {
			break
		}
		out = append(out, fmt.Sprintf(T("%s: %.1f GB (sıkıştırılmış %.1f GB)", "%s: %.1f GB (compressed %.1f GB)"), displayProc(f.Name), f.MemGB, f.CmprGB))
	}
	return out
}

func dockerRestart(hasContainers bool) Action {
	label := T("Docker'ı yeniden başlat (container yok, kayıp olmaz)", "Restart Docker (no containers, nothing lost)")
	if hasContainers {
		label = T("Docker'ı yeniden başlat (çalışan container'lar durur)", "Restart Docker (running containers stop)")
	}
	return Action{Label: label, Command: `osascript -e 'quit app "Docker"'; sleep 8; open -a Docker`}
}

// memActions points at the biggest real culprit first: an idle Docker VM,
// then the heaviest Claude sessions.
func memActions(c Config, s Snapshot) []Action {
	var out []Action
	if vm := dockerVM(s); vm != nil && vm.MemGB >= c.DockerIdleVMGB {
		a := dockerRestart(len(s.Docker.Containers) > 0)
		a.Label = fmt.Sprintf(T("%s · ~%.0f GB boşalır", "%s · frees ~%.0f GB"), a.Label, vm.MemGB)
		out = append(out, a)
	}
	out = append(out, bigKillCandidates(s.Sessions, 2)...)
	return append(out, activityMonitor())
}
