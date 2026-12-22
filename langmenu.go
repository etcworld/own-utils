package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"fyne.io/systray"
)

// saveLanguage writes the language key into config.json.
func saveLanguage(path, value string) error { return saveConfigKey(path, "language", value) }

// saveConfigKey writes one key into config.json and keeps every other key the
// user set.
func saveConfigKey(path, key string, value any) error {
	cfg := map[string]any{}
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		if err := json.Unmarshal(b, &cfg); err != nil {
			return fmt.Errorf("config.json is not valid JSON: %w", err)
		}
	}
	cfg[key] = value
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// restartSelf asks launchd to restart this agent from a separate process group,
// so the restart does not kill the process issuing it.
func restartSelf() {
	cmd := exec.Command("/bin/launchctl", "kickstart", "-k", fmt.Sprintf("gui/%d/com.own-utils", os.Getuid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		log.Printf("restart: %v", err)
	}
}

func addLanguageMenu(current string) {
	menu := systray.AddMenuItem(T("🌐 Dil", "🌐 Language"), "")
	opts := []struct{ value, label string }{
		{"auto", T("Otomatik (macOS dili)", "Automatic (macOS language)")},
		{"tr", "Türkçe"},
		{"en", "English"},
	}
	if current == "" {
		current = "auto"
	}
	for _, o := range opts {
		it := menu.AddSubMenuItemCheckbox(o.label, "", o.value == current)
		value := o.value
		go func() {
			for range it.ClickedCh {
				if value == current {
					continue
				}
				if err := saveLanguage(configPath(), value); err != nil {
					notify("own-utils", err.Error())
					continue
				}
				restartSelf()
			}
		}()
	}
}
