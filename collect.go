package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const gib = 1 << 30

type Proc struct {
	PID, PPID int
	RSSKB     int64
	CPU       float64
	Elapsed   time.Duration
	TTY       string
	Comm      string
}

type AppUsage struct {
	Name  string
	RSSKB int64
	CPU   float64
	Count int
}

type Session struct {
	PID       int
	TTY       string
	Age       time.Duration
	Dir       string
	TreeRSSKB int64
	TreeCPU   float64
	NProcs    int
	// From ~/.claude/sessions/<pid>.json when present.
	Name       string
	Status     string
	LastActive time.Time
}

type Container struct {
	Name     string
	CPUPerc  float64
	MemPerc  float64
	MemUsage string
	UsedGB   float64 // from MemUsage; MemPerc is relative to the container's own limit
}

type DockerInfo struct {
	AppRunning   bool
	Responsive   bool
	Err          string
	MemTotalGB   float64
	ReclaimGB    map[string]float64
	TotalReclaim float64
	Containers   []Container
}

type DirSize struct {
	Path string
	GB   float64
}

type Snapshot struct {
	At           time.Time
	NCPU         int
	MemTotalGB   float64
	MemFreePct   int
	SwapUsedGB   float64
	SwapTotalGB  float64
	Load1, Load5 float64
	TopMem       []AppUsage
	TopCPU       []AppUsage
	Sessions     []Session
	DiskFreeGB   float64
	DiskTotalGB  float64
	DiskETAHours float64 // negative when unknown
	Docker       DockerInfo
	BigDirs      []DirSize
	Errors       []string

	VM           VMCounters
	Rates        VMRates // per second since the previous sample; Valid false on the first
	Footprints   []Footprint
	UptimeHours  float64
	Tests        []TestProc
	Worktrees    []Worktree
	CPUIdlePct   float64 // negative when unknown
	Update       UpdateInfo
	SpotlightCPU float64
	Spotlight    SpotlightFinding
	Cleanups     CleanupTotals
}

// CleanupTotals is what the automatic cleanups freed today, in GiB.
type CleanupTotals struct {
	Day                         string
	GoCache, GoWorkDirs, Docker float64
	Events                      []CleanupEvent // newest first, kept across days
}

type CleanupEvent struct {
	At   time.Time
	Kind string // gocache, workdirs or docker
	GB   float64
}

// TestProc is a running Go test binary and the Claude session that started it.
type TestProc struct {
	PID     int
	Name    string
	Elapsed time.Duration
	RSSGB   float64
	CPU     float64
	Session string
}

func testProcs(procs []Proc, sessions []Session) []TestProc {
	byPID := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
	}
	names := make(map[int]string, len(sessions))
	for _, s := range sessions {
		names[s.PID] = displayName(s)
	}
	var out []TestProc
	for _, p := range procs {
		base := filepath.Base(p.Comm)
		if !strings.HasSuffix(base, ".test") {
			continue
		}
		t := TestProc{PID: p.PID, Name: base, Elapsed: p.Elapsed, RSSGB: float64(p.RSSKB) / (1 << 20), CPU: p.CPU, Session: "?"}
		pp := p.PPID
		for hops := 0; pp > 1 && hops < 64; hops++ {
			if n, ok := names[pp]; ok {
				t.Session = n
				break
			}
			q, ok := byPID[pp]
			if !ok {
				break
			}
			pp = q.PPID
		}
		out = append(out, t)
	}
	return out
}

// VMCounters are cumulative page counters from vm_stat.
type VMCounters struct {
	PageSize                    float64
	Swapins, Swapouts           float64
	Compressions, Decompression float64
	CompressorOccupied          float64 // pages of RAM the compressor uses
	CompressorStored            float64 // pages of data held compressed
}

type VMRates struct {
	Valid                        bool
	SwapInMBps, SwapOutMBps      float64
	CompressMBps, DecompressMBps float64
}

// Footprint is a process's memory as Activity Monitor shows it; it includes
// compressed pages, which RSS from ps leaves out.
type Footprint struct {
	PID    int
	Name   string
	MemGB  float64
	CmprGB float64
	CPU    float64
}

func (v VMCounters) GB(pages float64) float64 { return pages * v.PageSize / gib }

func collectVM() VMCounters {
	out, err := run(3*time.Second, "vm_stat")
	if err != nil {
		return VMCounters{}
	}
	v := VMCounters{PageSize: 16384}
	for _, l := range lines(out) {
		if strings.Contains(l, "page size of") {
			f := strings.Fields(l)
			for i, w := range f {
				if w == "of" && i+1 < len(f) {
					v.PageSize, _ = strconv.ParseFloat(f[i+1], 64)
				}
			}
			continue
		}
		k, val, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		n, _ := strconv.ParseFloat(strings.Trim(strings.TrimSpace(val), "."), 64)
		switch k {
		case "Swapins":
			v.Swapins = n
		case "Swapouts":
			v.Swapouts = n
		case "Compressions":
			v.Compressions = n
		case "Decompressions":
			v.Decompression = n
		case "Pages occupied by compressor":
			v.CompressorOccupied = n
		case "Pages stored in compressor":
			v.CompressorStored = n
		}
	}
	return v
}

func vmRates(prev, cur VMCounters, secs float64) VMRates {
	if prev.PageSize == 0 || cur.PageSize == 0 || secs <= 0 {
		return VMRates{}
	}
	mb := func(a, b float64) float64 {
		d := b - a
		if d < 0 {
			d = 0
		}
		return d * cur.PageSize / (1 << 20) / secs
	}
	return VMRates{
		Valid:          true,
		SwapInMBps:     mb(prev.Swapins, cur.Swapins),
		SwapOutMBps:    mb(prev.Swapouts, cur.Swapouts),
		CompressMBps:   mb(prev.Compressions, cur.Compressions),
		DecompressMBps: mb(prev.Decompression, cur.Decompression),
	}
}

// parseTopSize reads top's "16G", "7865M+", "512K-" and returns GiB.
func parseTopSize(s string) float64 {
	s = strings.TrimRight(s, "+-")
	if s == "" {
		return 0
	}
	mult := 1.0 / gib
	switch s[len(s)-1] {
	case 'K':
		mult = 1.0 / (1 << 20)
	case 'M':
		mult = 1.0 / (1 << 10)
	case 'G':
		mult = 1
	case 'T':
		mult = 1 << 10
	}
	n, _ := strconv.ParseFloat(strings.TrimRight(s, "BKMGT"), 64)
	return n * mult
}

// parseTop reads the last sample of `top -l N` (the first one's CPU line is
// not a live reading): CPU idle percent, -1 when missing, and pid,mem,cmprs rows.
func parseTop(out string) (idle float64, rows [][]string) {
	idle = -1
	header := false
	for _, l := range lines(out) {
		if rest, ok := strings.CutPrefix(l, "CPU usage:"); ok {
			for _, part := range strings.Split(rest, ",") {
				if v, ok := strings.CutSuffix(strings.TrimSpace(part), "% idle"); ok {
					idle, _ = strconv.ParseFloat(v, 64)
				}
			}
			header, rows = false, nil
			continue
		}
		f := strings.Fields(l)
		if len(f) >= 3 && f[0] == "PID" {
			header = true
			continue
		}
		if header && len(f) >= 3 {
			rows = append(rows, f[:3])
		}
	}
	return idle, rows
}

func collectFootprints(procs []Proc) (idle float64, fps []Footprint) {
	out, err := run(15*time.Second, "top", "-l", "2", "-s", "1", "-o", "mem", "-n", "40", "-stats", "pid,mem,cmprs")
	if err != nil {
		return -1, nil
	}
	byPID := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
	}
	idle, rows := parseTop(out)
	for _, f := range rows {
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		fp := Footprint{PID: pid, MemGB: parseTopSize(f[1]), CmprGB: parseTopSize(f[2]), Name: "?"}
		if p, ok := byPID[pid]; ok {
			fp.Name, fp.CPU = appName(p.Comm), p.CPU
		}
		fps = append(fps, fp)
	}
	return idle, fps
}

func uptimeHours() float64 {
	// "{ sec = 1794036235, usec = 889372 } Sat Nov  7 07:23:55 2026"
	v := sysctl("kern.boottime")
	f := strings.Fields(strings.NewReplacer(",", " ", "=", " ").Replace(v))
	for i, w := range f {
		if w == "sec" && i+1 < len(f) {
			sec, _ := strconv.ParseInt(f[i+1], 10, 64)
			if sec > 0 {
				return time.Since(time.Unix(sec, 0)).Hours()
			}
		}
	}
	return 0
}

func run(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return string(out), fmt.Errorf(T("%s %s içinde yanıt vermedi", "%s did not respond within %s"), name, timeout)
	}
	return string(out), err
}

func sysctl(key string) string {
	out, err := run(3*time.Second, "sysctl", "-n", key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func collect() Snapshot {
	s := Snapshot{At: time.Now(), DiskETAHours: -1}
	s.NCPU, _ = strconv.Atoi(sysctl("hw.ncpu"))
	if s.NCPU == 0 {
		s.NCPU = 1
	}
	memBytes, _ := strconv.ParseFloat(sysctl("hw.memsize"), 64)
	s.MemTotalGB = memBytes / gib
	s.MemFreePct, _ = strconv.Atoi(sysctl("kern.memorystatus_level"))
	s.SwapTotalGB, s.SwapUsedGB = parseSwap(sysctl("vm.swapusage"))
	s.Load1, s.Load5 = parseLoad(sysctl("vm.loadavg"))

	procs, err := listProcs()
	if err != nil {
		s.Errors = append(s.Errors, "ps: "+err.Error())
	}
	s.TopMem, s.TopCPU = topApps(procs, 6)
	s.Sessions = claudeSessions(procs)
	s.Tests = testProcs(procs, s.Sessions)
	s.SpotlightCPU = spotlightCPU(procs)
	s.VM = collectVM()
	s.CPUIdlePct, s.Footprints = collectFootprints(procs)
	s.UptimeHours = uptimeHours()

	var st syscall.Statfs_t
	if err := syscall.Statfs("/System/Volumes/Data", &st); err == nil {
		s.DiskFreeGB = float64(st.Bavail) * float64(st.Bsize) / gib
		s.DiskTotalGB = float64(st.Blocks) * float64(st.Bsize) / gib
	} else {
		s.Errors = append(s.Errors, "statfs: "+err.Error())
	}

	s.Docker = collectDocker(procs)
	return s
}

// parseSwap reads "total = 2048.00M  used = 1024.00M  free = ...".
func parseSwap(v string) (total, used float64) {
	f := strings.Fields(v)
	for i := 0; i+2 < len(f); i++ {
		if f[i+1] != "=" {
			continue
		}
		n := parseSysctlSize(f[i+2])
		switch f[i] {
		case "total":
			total = n
		case "used":
			used = n
		}
	}
	return total, used
}

func parseSysctlSize(s string) float64 {
	mult := 1.0 / 1024
	switch {
	case strings.HasSuffix(s, "G"):
		mult = 1
	case strings.HasSuffix(s, "K"):
		mult = 1.0 / (1024 * 1024)
	}
	n, _ := strconv.ParseFloat(strings.TrimRight(s, "KMG"), 64)
	return n * mult
}

// parseLoad reads "{ 3.12 2.80 2.50 }".
func parseLoad(v string) (l1, l5 float64) {
	f := strings.Fields(strings.Trim(v, "{} "))
	if len(f) >= 2 {
		l1, _ = strconv.ParseFloat(f[0], 64)
		l5, _ = strconv.ParseFloat(f[1], 64)
	}
	return l1, l5
}

func parseEtime(s string) time.Duration {
	var days int
	if i := strings.IndexByte(s, '-'); i >= 0 {
		days, _ = strconv.Atoi(s[:i])
		s = s[i+1:]
	}
	var h, m, sec int
	p := strings.Split(s, ":")
	switch len(p) {
	case 3:
		h, _ = strconv.Atoi(p[0])
		m, _ = strconv.Atoi(p[1])
		sec, _ = strconv.Atoi(p[2])
	case 2:
		m, _ = strconv.Atoi(p[0])
		sec, _ = strconv.Atoi(p[1])
	}
	return time.Duration(days)*24*time.Hour + time.Duration(h)*time.Hour +
		time.Duration(m)*time.Minute + time.Duration(sec)*time.Second
}

func listProcs() ([]Proc, error) {
	out, err := run(5*time.Second, "ps", "-axo", "pid=,ppid=,rss=,%cpu=,etime=,tty=,comm=")
	if err != nil {
		return nil, err
	}
	var procs []Proc
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 7 {
			continue
		}
		p := Proc{TTY: f[5], Comm: strings.Join(f[6:], " "), Elapsed: parseEtime(f[4])}
		p.PID, _ = strconv.Atoi(f[0])
		p.PPID, _ = strconv.Atoi(f[1])
		p.RSSKB, _ = strconv.ParseInt(f[2], 10, 64)
		p.CPU, _ = strconv.ParseFloat(strings.ReplaceAll(f[3], ",", "."), 64)
		procs = append(procs, p)
	}
	return procs, nil
}

func appName(comm string) string {
	if i := strings.Index(comm, ".app/"); i >= 0 {
		return filepath.Base(comm[:i])
	}
	return filepath.Base(comm)
}

func topApps(procs []Proc, n int) (byMem, byCPU []AppUsage) {
	m := map[string]*AppUsage{}
	for _, p := range procs {
		name := appName(p.Comm)
		a := m[name]
		if a == nil {
			a = &AppUsage{Name: name}
			m[name] = a
		}
		a.RSSKB += p.RSSKB
		a.CPU += p.CPU
		a.Count++
	}
	all := make([]AppUsage, 0, len(m))
	for _, a := range m {
		all = append(all, *a)
	}
	byMem = append([]AppUsage(nil), all...)
	sort.Slice(byMem, func(i, j int) bool { return byMem[i].RSSKB > byMem[j].RSSKB })
	byCPU = append([]AppUsage(nil), all...)
	sort.Slice(byCPU, func(i, j int) bool { return byCPU[i].CPU > byCPU[j].CPU })
	if len(byMem) > n {
		byMem = byMem[:n]
	}
	if len(byCPU) > n {
		byCPU = byCPU[:n]
	}
	return byMem, byCPU
}

func isClaude(p Proc) bool { return filepath.Base(p.Comm) == "claude" }

// claudeSessions returns one entry per interactive Claude Code CLI, with the
// memory and CPU of its whole process tree (MCP servers, builds, tests...).
func claudeSessions(procs []Proc) []Session {
	byPID := make(map[int]Proc, len(procs))
	children := map[int][]int{}
	for _, p := range procs {
		byPID[p.PID] = p
		children[p.PPID] = append(children[p.PPID], p.PID)
	}
	var out []Session
	for _, p := range procs {
		if !isClaude(p) || p.TTY == "??" {
			continue
		}
		nested := false
		pp := p.PPID
		for hops := 0; pp > 1 && hops < 64; hops++ {
			q, ok := byPID[pp]
			if !ok {
				break
			}
			if isClaude(q) {
				nested = true
				break
			}
			pp = q.PPID
		}
		if nested {
			continue
		}
		s := Session{PID: p.PID, TTY: p.TTY, Age: p.Elapsed}
		seen := map[int]bool{}
		stack := []int{p.PID}
		for len(stack) > 0 {
			pid := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[pid] {
				continue
			}
			seen[pid] = true
			q := byPID[pid]
			s.TreeRSSKB += q.RSSKB
			s.TreeCPU += q.CPU
			s.NProcs++
			stack = append(stack, children[pid]...)
		}
		out = append(out, s)
	}
	fillCwd(out)
	fillMeta(out)
	sort.Slice(out, func(i, j int) bool { return out[i].TreeRSSKB > out[j].TreeRSSKB })
	return out
}

func fillCwd(ss []Session) {
	if len(ss) == 0 {
		return
	}
	pids := make([]string, len(ss))
	for i, s := range ss {
		pids[i] = strconv.Itoa(s.PID)
	}
	out, _ := run(5*time.Second, "lsof", "-a", "-d", "cwd", "-Fpn", "-p", strings.Join(pids, ","))
	dirs := map[int]string{}
	cur := 0
	for _, l := range lines(out) {
		switch l[0] {
		case 'p':
			cur, _ = strconv.Atoi(l[1:])
		case 'n':
			dirs[cur] = l[1:]
		}
	}
	home, _ := os.UserHomeDir()
	for i := range ss {
		d := dirs[ss[i].PID]
		if home != "" && strings.HasPrefix(d, home) {
			d = "~" + d[len(home):]
		}
		ss[i].Dir = d
	}
}

func fillMeta(ss []Session) {
	home, _ := os.UserHomeDir()
	for i := range ss {
		b, err := os.ReadFile(filepath.Join(home, ".claude", "sessions", fmt.Sprintf("%d.json", ss[i].PID)))
		if err != nil {
			continue
		}
		var meta struct {
			Name      string `json:"name"`
			Status    string `json:"status"`
			SessionID string `json:"sessionId"`
			UpdatedAt int64  `json:"updatedAt"`
		}
		if json.Unmarshal(b, &meta) != nil {
			continue
		}
		ss[i].Name, ss[i].Status = meta.Name, meta.Status
		if ss[i].Name == "" && len(meta.SessionID) >= 8 {
			ss[i].Name = meta.SessionID[:8]
		}
		if meta.UpdatedAt > 0 {
			ss[i].LastActive = time.UnixMilli(meta.UpdatedAt)
		}
	}
}

func collectDocker(procs []Proc) DockerInfo {
	var d DockerInfo
	for _, p := range procs {
		c := p.Comm
		if strings.Contains(c, "Docker.app/") || strings.Contains(c, "com.docker.") || strings.Contains(c, "OrbStack") {
			d.AppRunning = true
			break
		}
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return d
	}
	out, err := run(8*time.Second, "docker", "info", "--format", "{{.MemTotal}}")
	if err != nil {
		d.Err = err.Error()
		return d
	}
	d.Responsive = true
	mt, _ := strconv.ParseFloat(strings.TrimSpace(out), 64)
	d.MemTotalGB = mt / gib
	d.ReclaimGB = map[string]float64{}
	if out, err := run(20*time.Second, "docker", "system", "df", "--format", "{{json .}}"); err == nil {
		for _, l := range lines(out) {
			var r struct{ Type, Reclaimable string }
			if json.Unmarshal([]byte(l), &r) == nil {
				gb := parseDockerSize(r.Reclaimable)
				d.ReclaimGB[r.Type] = gb
				d.TotalReclaim += gb
			}
		}
	}
	if out, err := run(20*time.Second, "docker", "stats", "--no-stream", "--format", "{{json .}}"); err == nil {
		for _, l := range lines(out) {
			var r struct{ Name, CPUPerc, MemPerc, MemUsage string }
			if json.Unmarshal([]byte(l), &r) == nil {
				d.Containers = append(d.Containers, Container{
					Name: r.Name, CPUPerc: parsePct(r.CPUPerc), MemPerc: parsePct(r.MemPerc), MemUsage: r.MemUsage,
					UsedGB: parseDockerSize(strings.TrimSpace(strings.Split(r.MemUsage, "/")[0])),
				})
			}
		}
	}
	return d
}

// parseDockerSize reads values like "5.929GB (97%)" and returns GiB.
func parseDockerSize(s string) float64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	v := f[0]
	i := strings.IndexFunc(v, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if i < 0 {
		i = len(v)
	}
	n, _ := strconv.ParseFloat(v[:i], 64)
	mult := map[string]float64{
		"B": 1, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12,
		"KIB": 1 << 10, "MIB": 1 << 20, "GIB": 1 << 30, "TIB": 1 << 40,
	}[strings.ToUpper(v[i:])]
	return n * mult / gib
}

func parsePct(s string) float64 {
	n, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "%"), 64)
	return n
}

func expandHome(p, home string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// measureTargets lists what du measures for dir: its children minus Apple's
// com.apple.* folders, whose media and app data trigger privacy prompts.
func measureTargets(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var targets []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "com.apple.") {
			continue
		}
		targets = append(targets, filepath.Join(dir, e.Name()))
	}
	return targets
}

func sumDuKB(out string) float64 {
	var kb float64
	for _, l := range lines(out) {
		if f := strings.Fields(l); len(f) > 0 {
			n, _ := strconv.ParseFloat(f[0], 64)
			kb += n
		}
	}
	return kb
}

func measureDirs(paths []string) []DirSize {
	home, _ := os.UserHomeDir()
	var out []DirSize
	for _, p := range paths {
		full := expandHome(p, home)
		if _, err := os.Stat(full); err != nil {
			continue
		}
		targets := measureTargets(full)
		if len(targets) == 0 {
			out = append(out, DirSize{Path: p})
			continue
		}
		o, _ := run(3*time.Minute, "du", append([]string{"-sk"}, targets...)...)
		out = append(out, DirSize{Path: p, GB: sumDuKB(o) / (1 << 20)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GB > out[j].GB })
	return out
}
