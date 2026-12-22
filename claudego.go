package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/systray"
)

func claudeSettingsPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "settings.json")
}

// goLimit is the parallelism each Claude session's Go commands get: a third
// of the cores, at least 2, so several sessions fit on the machine together.
func goLimit(ncpu int) int {
	if n := ncpu / 3; n > 2 {
		return n
	}
	return 2
}

// withParallel returns GOFLAGS with its -p flag set to n, or removed when n
// is 0; every other flag stays as it was.
func withParallel(goflags string, n int) string {
	var keep []string
	for _, f := range strings.Fields(goflags) {
		if f == "-p" || strings.HasPrefix(f, "-p=") {
			continue
		}
		keep = append(keep, f)
	}
	if n > 0 {
		keep = append(keep, fmt.Sprintf("-p=%d", n))
	}
	return strings.Join(keep, " ")
}

// applyClaudeGoLimits sets or removes env.GOFLAGS -p and env.GOMAXPROCS, keeps
// every other key, reports a change, and never writes over invalid JSON.
func applyClaudeGoLimits(path string, enable bool, n int) (bool, error) {
	settings := map[string]any{}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &settings); err != nil {
			return false, fmt.Errorf("%s is not valid JSON: %w", path, err)
		}
	}
	env, _ := settings["env"].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	oldFlags, _ := env["GOFLAGS"].(string)
	oldProcs, _ := env["GOMAXPROCS"].(string)
	if enable {
		env["GOFLAGS"] = withParallel(oldFlags, n)
		env["GOMAXPROCS"] = strconv.Itoa(n)
	} else {
		if f := withParallel(oldFlags, 0); f == "" {
			delete(env, "GOFLAGS")
		} else {
			env["GOFLAGS"] = f
		}
		delete(env, "GOMAXPROCS")
	}
	newFlags, _ := env["GOFLAGS"].(string)
	newProcs, _ := env["GOMAXPROCS"].(string)
	if newFlags == oldFlags && newProcs == oldProcs {
		return false, nil
	}
	if len(env) == 0 {
		delete(settings, "env")
	} else {
		settings["env"] = env
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return false, err
	}
	tmp := fmt.Sprintf("%s.own-utils-tmp", path)
	if err := os.WriteFile(tmp, append(out, '\n'), 0o644); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, path)
}

func addGoLimitsMenu(m *Monitor, ncpu int) {
	n := goLimit(ncpu)
	label := fmt.Sprintf(T("Claude için Go sınırları (-p=%d, GOMAXPROCS=%d)", "Go limits for Claude (-p=%d, GOMAXPROCS=%d)"), n, n)
	it := systray.AddMenuItemCheckbox(label, T("Yeni Claude session'larının go build/test paralelliğini sınırlar", "Limits go build/test parallelism of new Claude sessions"), m.cfg.ClaudeGoLimits)
	go func() {
		for range it.ClickedCh {
			enable := !it.Checked()
			if _, err := applyClaudeGoLimits(claudeSettingsPath(), enable, n); err != nil {
				notify("own-utils", err.Error())
				continue
			}
			if err := saveConfigKey(configPath(), "claude_go_limits", enable); err != nil {
				notify("own-utils", err.Error())
			}
			if enable {
				it.Check()
				notify(T("Go sınırları açıldı", "Go limits on"), T("Yeni açılan Claude session'larında geçerli", "Applies to Claude sessions started from now on"))
			} else {
				it.Uncheck()
				notify(T("Go sınırları kapatıldı", "Go limits off"), T("Yeni açılan Claude session'larında geçerli", "Applies to Claude sessions started from now on"))
			}
		}
	}()
}
