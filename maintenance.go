package main

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var goWorkDirRe = regexp.MustCompile(`go-build[0-9]+`)

// goWorkDirsInUse returns the go-build work dirs a running process executes
// from, such as a long test binary at $WORK/b001/pkg.test.
func goWorkDirsInUse(procs []Proc) map[string]bool {
	used := map[string]bool{}
	for _, p := range procs {
		for _, m := range goWorkDirRe.FindAllString(p.Comm, -1) {
			used[m] = true
		}
	}
	return used
}

// lastWrite is the newest mtime of dir and its direct children; Go writes into
// b### subdirectories while a build runs.
func lastWrite(dir string) time.Time {
	latest := time.Time{}
	if info, err := os.Stat(dir); err == nil {
		latest = info.ModTime()
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest
}

func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// cleanGoWorkDirs removes go-build work dirs that Go left behind in tmp when a
// build or test was killed: untouched for maxAge and not used by any process.
func cleanGoWorkDirs(tmp string, maxAge time.Duration, inUse map[string]bool) (removed int, freedGB float64) {
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return 0, 0
	}
	cutoff := time.Now().Add(-maxAge)
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !goWorkDirRe.MatchString(name) || goWorkDirRe.FindString(name) != name || inUse[name] {
			continue
		}
		dir := filepath.Join(tmp, name)
		if lastWrite(dir).After(cutoff) {
			continue
		}
		size := dirSize(dir)
		if os.RemoveAll(dir) == nil {
			removed++
			freedGB += float64(size) / gib
		}
	}
	return removed, freedGB
}

// maintenanceLoop runs the cleanups that need no decision: stale Go work dirs
// hourly and a uv cache prune (unused entries only) daily.
func (m *Monitor) maintenanceLoop() {
	maxAge := time.Duration(m.cfg.GoWorkDirMaxAgeH * float64(time.Hour))
	var lastUV time.Time
	for {
		if m.cfg.GoWorkDirClean {
			procs, err := listProcs()
			if err == nil {
				n, gb := cleanGoWorkDirs(os.TempDir(), maxAge, goWorkDirsInUse(procs))
				if n > 0 {
					log.Printf("go work dirs: %d folders, %.1f GB", n, gb)
					m.recordCleanup("workdirs", gb)
					if gb >= 1 {
						notify(T("🧹 Yarım kalmış Go build klasörleri silindi", "🧹 Leftover Go build folders removed"), fmt.Sprintf(T("%d klasör, %.1f GB boşaldı", "%d folders, %.1f GB freed"), n, gb))
					}
				}
			}
		}
		if m.cfg.UVCachePrune && time.Since(lastUV) >= 24*time.Hour {
			if uv, err := exec.LookPath("uv"); err == nil {
				out, err := run(10*time.Minute, uv, "cache", "prune")
				lastUV = time.Now()
				if err != nil {
					log.Printf("uv cache prune: %v", err)
				} else if l := lines(out); len(l) > 0 {
					log.Printf("uv cache prune: %s", strings.Join(l[len(l)-1:], ""))
				}
			}
		}
		time.Sleep(time.Hour)
	}
}
