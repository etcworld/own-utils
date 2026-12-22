package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/fsnotify/fsevents"
)

var spotlightProcs = map[string]bool{"mds": true, "mds_stores": true, "mdworker_shared": true, "mdworker": true}

func spotlightCPU(procs []Proc) float64 {
	var cpu float64
	for _, p := range procs {
		if spotlightProcs[filepath.Base(p.Comm)] {
			cpu += p.CPU
		}
	}
	return cpu
}

// FolderChurn is a folder with many file changes; Indexed means Spotlight
// returns files from it, so its changes cost indexing work.
type FolderChurn struct {
	Path    string
	Events  int
	Indexed bool
}

type SpotlightFinding struct {
	At      time.Time
	CPU     float64
	Folders []FolderChurn
}

// churnKey groups a changed path into the folder worth naming: three levels
// below the home folder, three levels from the root elsewhere.
func churnKey(path, home string) string {
	base, rest := "", path
	if home != "" && strings.HasPrefix(path, home+"/") {
		base, rest = home, strings.TrimPrefix(path, home)
	}
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) > 3 {
		parts = parts[:3]
	}
	return base + "/" + strings.Join(parts, "/")
}

func topChurn(counts map[string]int, n int) []FolderChurn {
	var out []FolderChurn
	for p, c := range counts {
		out = append(out, FolderChurn{Path: p, Events: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Events > out[j].Events })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// sampleChurn counts file change events system-wide for d.
func sampleChurn(d time.Duration) map[string]int {
	home, _ := os.UserHomeDir()
	es := &fsevents.EventStream{Paths: []string{"/"}, Latency: 500 * time.Millisecond, Flags: fsevents.FileEvents | fsevents.WatchRoot}
	if err := es.Start(); err != nil {
		return nil
	}
	defer es.Stop()
	counts := map[string]int{}
	deadline := time.After(d)
	for {
		select {
		case evs := <-es.Events:
			for _, e := range evs {
				counts[churnKey("/"+strings.TrimPrefix(e.Path, "/"), home)]++
			}
		case <-deadline:
			return counts
		}
	}
}

func isIndexed(dir string) bool {
	out, err := run(10*time.Second, "mdfind", "-onlyin", dir, "-count", `kMDItemFSName == "*"`)
	if err != nil {
		return false
	}
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n > 0
}

// spotlightLoop samples file changes after Spotlight has been busy for three
// checks in a row, at most once an hour.
func (m *Monitor) spotlightLoop() {
	busy := 0
	var last time.Time
	for {
		time.Sleep(2 * time.Minute)
		s, _ := m.current()
		if s.SpotlightCPU < m.cfg.SpotlightCPUWarn {
			busy = 0
			continue
		}
		busy++
		if busy < 3 || time.Since(last) < time.Hour {
			continue
		}
		last = time.Now()
		folders := topChurn(sampleChurn(20*time.Second), 8)
		for i := range folders {
			folders[i].Indexed = isIndexed(folders[i].Path)
		}
		m.mu.Lock()
		m.spotlight = SpotlightFinding{At: last, CPU: s.SpotlightCPU, Folders: folders}
		m.mu.Unlock()
	}
}

const spotlightSettingsURL = "x-apple.systempreferences:com.apple.Spotlight-Settings.extension"

func spotlightAlert(c Config, s Snapshot) *Alert {
	f := s.Spotlight
	if s.SpotlightCPU < c.SpotlightCPUWarn || f.At.IsZero() || time.Since(f.At) > 2*time.Hour {
		return nil
	}
	home, _ := os.UserHomeDir()
	short := func(p string) string {
		if home != "" && strings.HasPrefix(p, home) {
			return "~" + p[len(home):]
		}
		return p
	}
	a := &Alert{Key: "spotlight", Level: Warn, Sustain: 1, Short: "Spotlight",
		Title: fmt.Sprintf(T("Spotlight indekslemesi CPU yiyor: %%%.0f", "Spotlight indexing uses CPU: %.0f%%"), s.SpotlightCPU)}
	var indexed int
	for _, fc := range f.Folders {
		if !fc.Indexed {
			continue
		}
		indexed++
		a.Lines = append(a.Lines, fmt.Sprintf(T("%s: 20 sn'de %d değişiklik, indeksleniyor", "%s: %d changes in 20 s, indexed"), short(fc.Path), fc.Events))
		a.Actions = append(a.Actions, Action{
			Label:   fmt.Sprintf(T("Spotlight dışına al: %s (yol kopyalanır, ayarlar açılır)", "Exclude from Spotlight: %s (copies the path, opens settings)"), short(fc.Path)),
			Command: fmt.Sprintf("printf %%s %s | pbcopy; open %s", shellQuote(fc.Path), shellQuote(spotlightSettingsURL)),
			Run:     true,
		})
	}
	if indexed == 0 {
		a.Lines = append(a.Lines, T("Sık değişen klasörlerin hiçbiri aramada görünmüyor; kaynak korumalı bir sistem klasörü olabilir",
			"None of the busiest folders shows up in search; the source may be a protected system folder"))
		for i, fc := range f.Folders {
			if i == 3 {
				break
			}
			a.Lines = append(a.Lines, fmt.Sprintf(T("%s: 20 sn'de %d değişiklik", "%s: %d changes in 20 s"), short(fc.Path), fc.Events))
		}
	}
	a.Lines = append(a.Lines,
		T("Sonucu: dışlanan klasördeki dosyalar Spotlight ve Finder aramasında çıkmaz",
			"Effect: files in an excluded folder no longer show up in Spotlight and Finder search"),
		T("Dosyalara, uygulamalara ve Time Machine yedeklerine etkisi yoktur; listeden çıkarınca geri gelir",
			"Files, apps and Time Machine backups are not affected; remove it from the list to undo"),
		T("Mail, Notlar gibi aramasını kullandığın uygulamaların klasörlerini dışlama",
			"Do not exclude folders of apps whose search you use, such as Mail or Notes"))
	a.Actions = append(a.Actions, Action{Label: T("Spotlight gizlilik ayarlarını aç", "Open Spotlight privacy settings"),
		Command: fmt.Sprintf("open %s", shellQuote(spotlightSettingsURL)), Run: true})
	return a
}
