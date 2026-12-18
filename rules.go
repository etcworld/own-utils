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
	Key     string
	Short   string
	Title   string
	Level   Level
	Lines   []string
	Actions []Action
	Sustain int // consecutive samples before a notification
}

func gbKB(kb int64) float64 { return float64(kb) / (1 << 20) }

func humanAge(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dg", int(d.Hours()/24))
	case d >= time.Hour:
		return fmt.Sprintf("%dsa", int(d.Hours()))
	default:
		return fmt.Sprintf("%ddk", int(d.Minutes()))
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
		state = fmt.Sprintf("💤 %s boşta · ", humanAge(idleFor(s)))
	}
	return fmt.Sprintf("%s · %s%.1f GB · %d süreç · %s · PID %d",
		displayName(s), state, gbKB(s.TreeRSSKB), s.NProcs, shortDir(s.Dir), s.PID)
}

func killAction(s Session) Action {
	state := "çalışıyor"
	if isIdle(s) {
		state = fmt.Sprintf("%s boşta", humanAge(idleFor(s)))
	}
	return Action{
		Label:   fmt.Sprintf("Kapat: %s · %s · %.1f GB", displayName(s), state, gbKB(s.TreeRSSKB)),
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
			out = append(out, fmt.Sprintf("%s: %.1f GB (%d süreç)", a.Name, gbKB(a.RSSKB), a.Count))
		} else {
			out = append(out, fmt.Sprintf("%s: %%%.0f CPU (%d süreç)", a.Name, a.CPU, a.Count))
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
	return Action{Label: "Activity Monitor'ü aç", Command: `open -a "Activity Monitor"`, Run: true}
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
			Label:   fmt.Sprintf("Docker: etiketsiz imaj, durmuş container ve build cache sil (~%.1f GB geri kazanılabilir)", s.Docker.TotalReclaim),
			Command: "docker container prune -f && docker image prune -f && docker builder prune -f",
		})
	}
	if gb := dirGB(s, "~/Library/Caches/go-build"); gb >= 5 {
		out = append(out, Action{Label: fmt.Sprintf("Go build cache temizle (%.1f GB)", gb), Command: "go clean -cache"})
	}
	if gb := dirGB(s, "~/.claude/projects"); gb >= 3 {
		out = append(out, Action{Label: fmt.Sprintf("Eski Claude transcript'lerini incele (%.1f GB)", gb), Command: "open ~/.claude/projects", Run: true})
	}
	if gb := dirGB(s, "~/go/pkg/mod"); gb >= 15 {
		out = append(out, Action{Label: fmt.Sprintf("Go module cache temizle (%.1f GB, sonra yeniden iner)", gb), Command: "go clean -modcache"})
	}
	if gb := dirGB(s, "~/Library/Caches"); gb >= 15 {
		out = append(out, Action{Label: fmt.Sprintf("~/Library/Caches'e bak (%.1f GB)", gb), Command: "open ~/Library/Caches", Run: true})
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
	claudeLine := fmt.Sprintf("Claude session'ları toplam: %.1f GB, %d süreç", gbKB(clRSS), clProcs)

	if s.MemFreePct > 0 && s.MemFreePct < c.MemFreeWarnPct {
		lvl := Warn
		if s.MemFreePct < c.MemFreeCritPct {
			lvl = Crit
		}
		a := Alert{Key: "mem", Level: lvl, Sustain: 2,
			Short: fmt.Sprintf("RAM %%%d", s.MemFreePct),
			Title: fmt.Sprintf("RAM azalıyor: %%%d boş", s.MemFreePct)}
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
			Title: fmt.Sprintf("Bellek diske yazılıyor: %.1f MB/sn (swap %.1f GB)", r.SwapOutMBps, s.SwapUsedGB)}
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
			Short: fmt.Sprintf("sıkıştırma %.1fG/s", r.CompressMBps/1024),
			Title: fmt.Sprintf("Bellek sıkıştırma yoğun: %.0f MB/sn, sıkıştırılmış %.0f GB RAM tutuyor",
				r.CompressMBps, s.VM.GB(s.VM.CompressorOccupied))}
		a.Lines = footprintLines(s, 5, true)
		a.Actions = memActions(c, s)
		add(a)
	}

	if vm := dockerVM(s); vm != nil && s.Docker.Responsive && len(s.Docker.Containers) == 0 && vm.MemGB >= c.DockerIdleVMGB {
		add(Alert{Key: "docker-idle-vm", Level: Warn, Sustain: 2, Short: "Docker boşta",
			Title: fmt.Sprintf("Docker'da container yok ama VM %.0f GB RAM tutuyor", vm.MemGB),
			Lines: []string{
				fmt.Sprintf("VM bellek %.1f GB, sıkıştırılmış %.1f GB", vm.MemGB, vm.CmprGB),
				"Kalıcı çözüm: Docker Desktop › Settings › Resources: bellek limitini düşür, Resource Saver'ı aç",
			},
			Actions: []Action{dockerRestart(false), {Label: "Docker Desktop'ı aç", Command: "open -a Docker", Run: true}}})
	}

	if fs := findFootprint(s, "fseventsd"); fs != nil && fs.MemGB >= c.FseventsdWarnGB {
		add(Alert{Key: "fseventsd", Level: Warn, Sustain: 2, Short: "fseventsd",
			Title: fmt.Sprintf("fseventsd anormal büyük: %.1f GB (normali birkaç yüz MB)", fs.MemGB),
			Lines: []string{
				fmt.Sprintf("CPU %%%.0f · sıkıştırılmış %.1f GB", fs.CPU, fs.CmprGB),
				"Çok sayıda worktree ve paralel build dosya olayı üretiyor",
				fmt.Sprintf("Makine %.0f gündür açık; yeniden başlatma en temiz çözüm", s.UptimeHours/24),
			},
			Actions: []Action{{Label: "fseventsd'yi yeniden başlat (sistem otomatik açar)", Command: "sudo killall fseventsd"}}})
	}

	if ratio := s.Load5 / float64(s.NCPU); ratio >= c.LoadWarnRatio {
		lvl := Warn
		if ratio >= c.LoadCritRatio {
			lvl = Crit
		}
		a := Alert{Key: "cpu", Level: lvl, Sustain: 3,
			Short: fmt.Sprintf("CPU %.0f", s.Load5),
			Title: fmt.Sprintf("CPU yükü yüksek: %.1f (%d çekirdek)", s.Load5, s.NCPU)}
		a.Lines = appLines(s.TopCPU, 4, false)
		busy := append([]Session(nil), s.Sessions...)
		sort.Slice(busy, func(i, j int) bool { return busy[i].TreeCPU > busy[j].TreeCPU })
		for i, ss := range busy {
			if i == 2 || ss.TreeCPU < 50 {
				break
			}
			ka := killAction(ss)
			ka.Label = fmt.Sprintf("%s (%%%.0f CPU)", ka.Label, ss.TreeCPU)
			a.Actions = append(a.Actions, ka)
		}
		a.Actions = append(a.Actions, activityMonitor())
		add(a)
	}

	if s.DiskTotalGB > 0 {
		lvl, title, short := Level(-1), "", ""
		if s.DiskFreeGB < c.DiskWarnGB {
			lvl, title, short = Warn, fmt.Sprintf("Disk azalıyor: %.0f GB boş", s.DiskFreeGB), fmt.Sprintf("disk %.0fG", s.DiskFreeGB)
			if s.DiskFreeGB < c.DiskCritGB {
				lvl = Crit
			}
		}
		if s.DiskETAHours >= 0 && s.DiskETAHours < c.DiskETAWarnHours && lvl < Warn {
			lvl, short = Warn, fmt.Sprintf("disk ~%.0fsa", s.DiskETAHours)
			title = fmt.Sprintf("Disk hızla doluyor: ~%.0f saatte %.0f GB altına iner", s.DiskETAHours, c.DiskCritGB)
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
				a.Lines = append(a.Lines, fmt.Sprintf("Docker geri kazanılabilir: %.1f GB", s.Docker.TotalReclaim))
			}
			a.Actions = diskActions(s)
			add(a)
		}
	}

	d := s.Docker
	if d.AppRunning && !d.Responsive {
		add(Alert{Key: "docker-down", Level: Crit, Sustain: 3, Short: "Docker",
			Title: "Docker yanıt vermiyor",
			Lines: []string{d.Err},
			Actions: []Action{{
				Label:   "Docker Desktop'ı yeniden başlat (çalışan container'lar durur)",
				Command: `osascript -e 'quit app "Docker"'; sleep 8; open -a Docker`,
			}}})
	}
	if d.Responsive {
		var total float64
		for _, ct := range d.Containers {
			total += ct.MemPerc
			if ct.MemPerc >= c.DockerCtrMemPct {
				add(Alert{Key: "docker-ctr-" + ct.Name, Level: Warn, Sustain: 2, Short: "container",
					Title: fmt.Sprintf("Container %s belleğin %%%.0f'ini kullanıyor", ct.Name, ct.MemPerc),
					Lines: []string{ct.MemUsage},
					Actions: []Action{
						{Label: "docker stats", Command: "docker stats"},
						{Label: "Container'ı yeniden başlat", Command: "docker restart " + ct.Name},
					}})
			}
		}
		if total >= 90 {
			a := Alert{Key: "docker-vm-mem", Level: Warn, Sustain: 2, Short: "Docker RAM",
				Title: fmt.Sprintf("Docker VM belleği dolu: %%%.0f (%.0f GB)", total, d.MemTotalGB)}
			for _, ct := range d.Containers {
				a.Lines = append(a.Lines, fmt.Sprintf("%s: %%%.0f · %s", ct.Name, ct.MemPerc, ct.MemUsage))
			}
			a.Actions = []Action{{Label: "Çalışan container'ları listele", Command: "docker ps"}}
			add(a)
		}
		if d.TotalReclaim >= c.DockerReclaimGB {
			a := Alert{Key: "docker-reclaim", Level: Info, Short: "Docker",
				Title: fmt.Sprintf("Docker'da %.1f GB geri kazanılabilir", d.TotalReclaim)}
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
			Title: fmt.Sprintf("%d paralel Claude session açık", len(s.Sessions)),
			Lines: []string{claudeLine}, Actions: killCandidates(s.Sessions, 4)})
	}
	for _, ss := range s.Sessions {
		if gbKB(ss.TreeRSSKB) >= c.SessionTreeWarnGB {
			add(Alert{Key: fmt.Sprintf("sess-big-%d", ss.PID), Level: Warn, Sustain: 2,
				Short: displayName(ss),
				Title: fmt.Sprintf("Session '%s' %.1f GB kullanıyor", displayName(ss), gbKB(ss.TreeRSSKB)),
				Lines: []string{fmt.Sprintf("%s · %d süreç · PID %d", shortDir(ss.Dir), ss.NProcs, ss.PID)},
				Actions: []Action{
					{Label: "Alt süreçleri listele", Command: fmt.Sprintf("pgrep -lP %d", ss.PID)},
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
		a := Alert{Key: "stale", Level: Info, Short: "eski session"}
		for i, ss := range stale {
			rss += ss.TreeRSSKB
			if i < 6 {
				a.Actions = append(a.Actions, killAction(ss))
			}
		}
		a.Title = fmt.Sprintf("%d session %.0f saatten uzun süredir boşta (%.1f GB)", len(stale), c.SessionStaleHours, gbKB(rss))
		add(a)
	}

	for _, t := range s.Tests {
		long := t.Elapsed >= time.Duration(c.RunawayTestMin)*time.Minute
		big := t.RSSGB >= c.RunawayTestGB
		if !long && !big {
			continue
		}
		why := fmt.Sprintf("%s çalışıyor", humanAge(t.Elapsed))
		if big {
			why = fmt.Sprintf("%s · %.1f GB RAM", why, t.RSSGB)
		}
		add(Alert{Key: fmt.Sprintf("test-%d", t.PID), Level: Warn, Sustain: 2, Short: t.Name,
			Title: fmt.Sprintf("Kaçak test: %s (%s)", t.Name, why),
			Lines: []string{
				fmt.Sprintf("Session: %s", t.Session),
				fmt.Sprintf("CPU %%%.0f · PID %d", t.CPU, t.PID),
				"Takılmış olabilir; session'a bak, gerekiyorsa testi durdur",
			},
			Actions: []Action{{Label: fmt.Sprintf("Testi durdur (PID %d)", t.PID), Command: fmt.Sprintf("kill %d", t.PID)}}})
	}

	var removable []Worktree
	for _, w := range s.Worktrees {
		if !w.InUse {
			removable = append(removable, w)
		}
	}
	if len(removable) > 0 {
		a := Alert{Key: "worktrees", Level: Info, Short: "worktree",
			Title: fmt.Sprintf("%d worktree'nin PR'ı kapanmış, silinebilir", len(removable))}
		for _, w := range removable {
			state := "merge edildi"
			if w.State == "CLOSED" {
				state = "kapatıldı"
			}
			if w.Dirty {
				a.Lines = append(a.Lines, fmt.Sprintf("⚠️ %s: commit edilmemiş değişiklik var (PR #%d %s)", w.Branch, w.PR, state))
				continue
			}
			a.Actions = append(a.Actions, Action{
				Label:   fmt.Sprintf("Sil: %s (PR #%d %s)", w.Branch, w.PR, state),
				Command: fmt.Sprintf("git -C %s worktree remove %s", w.Repo, w.Display),
			})
		}
		add(a)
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
		out = append(out, fmt.Sprintf("%s: %.1f GB (sıkıştırılmış %.1f GB)", displayProc(f.Name), f.MemGB, f.CmprGB))
	}
	return out
}

func dockerRestart(hasContainers bool) Action {
	label := "Docker'ı yeniden başlat (container yok, kayıp olmaz)"
	if hasContainers {
		label = "Docker'ı yeniden başlat (çalışan container'lar durur)"
	}
	return Action{Label: label, Command: `osascript -e 'quit app "Docker"'; sleep 8; open -a Docker`}
}

// memActions points at the biggest real culprit first: an idle Docker VM,
// then the heaviest Claude sessions.
func memActions(c Config, s Snapshot) []Action {
	var out []Action
	if vm := dockerVM(s); vm != nil && vm.MemGB >= c.DockerIdleVMGB {
		a := dockerRestart(len(s.Docker.Containers) > 0)
		a.Label = fmt.Sprintf("%s · ~%.0f GB boşalır", a.Label, vm.MemGB)
		out = append(out, a)
	}
	out = append(out, bigKillCandidates(s.Sessions, 2)...)
	return append(out, activityMonitor())
}
