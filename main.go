// Command own-utils is a macOS menu bar monitor for memory, CPU, disk, Docker
// and parallel Claude Code sessions that suggests fixes before things break.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

func main() {
	os.Setenv("PATH", fmt.Sprintf("/usr/local/bin:/opt/homebrew/bin:%s:/usr/sbin:/sbin", os.Getenv("PATH")))
	cfg := loadConfig()
	setLang(cfg.Language)
	m := newMonitor(cfg)

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "status":
			m.silent = true
			if len(os.Args) < 3 || os.Args[2] != "-fast" {
				m.refreshBigDirs()
			}
			first, _ := m.tick()
			m.worktrees = findStaleWorktrees(cfg.WorktreeRepos, first.Sessions)
			time.Sleep(5 * time.Second)
			s, as := m.tick()
			fmt.Print(report(s, as))
		case "notify-test":
			notify("own-utils", T("Bildirimler çalışıyor", "Notifications work"))
		case "config":
			b, _ := json.MarshalIndent(cfg, "", "  ")
			fmt.Printf("# %s\n%s\n", configPath(), b)
		default:
			fmt.Fprintln(os.Stderr, "usage: own-utils [status [-fast] | notify-test | config]")
			os.Exit(2)
		}
		return
	}
	runUI(m)
}
