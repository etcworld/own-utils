package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type UpdateInfo struct {
	Latest string // newest vX.Y.Z tag on origin, empty when unknown
}

func (u UpdateInfo) Available() bool { return u.Latest != "" && newerVersion(u.Latest, appVersion) }

func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// newerVersion reports whether a is a higher version than b.
func newerVersion(a, b string) bool {
	va, okA := parseVersion(a)
	vb, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// latestTag picks the highest vX.Y.Z from `git ls-remote --tags --refs` output.
func latestTag(lsRemote string) string {
	best := ""
	for _, l := range lines(lsRemote) {
		_, ref, ok := strings.Cut(l, "refs/tags/")
		if !ok {
			continue
		}
		if _, valid := parseVersion(ref); valid && (best == "" || newerVersion(ref, best)) {
			best = ref
		}
	}
	return best
}

func checkLatest(dir string) (string, error) {
	out, err := run(30*time.Second, "git", "-C", dir, "ls-remote", "--tags", "--refs", "origin")
	if err != nil {
		return "", err
	}
	return latestTag(out), nil
}

// updateLoop checks origin a minute after start and every 6 hours, and
// notifies once per new version.
func (m *Monitor) updateLoop() {
	if sourceDir == "" {
		return
	}
	notified := ""
	time.Sleep(time.Minute)
	for {
		tag, err := checkLatest(sourceDir)
		if err != nil {
			log.Printf("update check: %v", err)
		} else {
			m.mu.Lock()
			m.update = UpdateInfo{Latest: tag}
			m.mu.Unlock()
			if newerVersion(tag, appVersion) && tag != notified {
				notified = tag
				notify(fmt.Sprintf(T("⬆️ OwnUtils %s çıktı", "⬆️ OwnUtils %s is out"), tag),
					fmt.Sprintf(T("Şu an v%s kullanıyorsun; menüden güncelleyebilirsin", "You run v%s; update from the menu"), appVersion))
			}
		}
		time.Sleep(6 * time.Hour)
	}
}

// applyUpdate pulls and reinstalls in a separate process group, because
// make install restarts this launchd job and would kill a child in its group.
func applyUpdate() {
	if sourceDir == "" {
		notify("own-utils", T("Kaynak klasör bilinmiyor; make install ile yeniden kur", "Source folder unknown; reinstall with make install"))
		return
	}
	if st, err := run(15*time.Second, "git", "-C", sourceDir, "status", "--porcelain"); err != nil || strings.TrimSpace(st) != "" {
		notify(T("Güncelleme yapılmadı", "Update skipped"),
			fmt.Sprintf(T("%s içinde commit edilmemiş değişiklik var", "%s has uncommitted changes"), sourceDir))
		return
	}
	home, _ := os.UserHomeDir()
	logPath := filepath.Join(home, "Library", "Logs", "own-utils.log")
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		notify(T("Güncelleme başlatılamadı", "Update could not start"), err.Error())
		return
	}
	defer f.Close()
	script := fmt.Sprintf(`git -C %s pull --ff-only && make -C %s install || osascript -e %s`,
		shellQuote(sourceDir), shellQuote(sourceDir),
		shellQuote(fmt.Sprintf(`display notification "%s" with title "own-utils"`, T("Güncelleme başarısız, log'a bak", "Update failed, see the log"))))
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		notify(T("Güncelleme başlatılamadı", "Update could not start"), err.Error())
		return
	}
	log.Printf("update started (pid %d)", cmd.Process.Pid)
	notify("own-utils", T("Güncelleniyor; uygulama birazdan yeniden açılacak", "Updating; the app will restart shortly"))
}
