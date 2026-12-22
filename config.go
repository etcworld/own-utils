package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

type Config struct {
	Language             string   `json:"language"`
	IntervalSec          int      `json:"interval_sec"`
	NotifyCooldownMin    int      `json:"notify_cooldown_min"`
	MemFreeWarnPct       int      `json:"mem_free_warn_pct"`
	MemFreeCritPct       int      `json:"mem_free_crit_pct"`
	SwapOutWarnMBps      float64  `json:"swapout_warn_mbps"`
	SwapOutCritMBps      float64  `json:"swapout_crit_mbps"`
	CompressWarnMBps     float64  `json:"compress_warn_mbps"`
	CompressCritMBps     float64  `json:"compress_crit_mbps"`
	DockerIdleVMGB       float64  `json:"docker_idle_vm_warn_gb"`
	FseventsdWarnGB      float64  `json:"fseventsd_warn_gb"`
	CPUIdleWarnPct       float64  `json:"cpu_idle_warn_pct"`
	CPUIdleCritPct       float64  `json:"cpu_idle_crit_pct"`
	DiskWarnGB           float64  `json:"disk_warn_gb"`
	DiskCritGB           float64  `json:"disk_crit_gb"`
	DiskETAWarnHours     float64  `json:"disk_eta_warn_hours"`
	DockerReclaimGB      float64  `json:"docker_reclaim_info_gb"`
	DockerCtrMemPct      float64  `json:"docker_container_mem_warn_pct"`
	DockerIdleCleanup    bool     `json:"docker_idle_cleanup"`
	DockerIdleCleanupMin int      `json:"docker_idle_cleanup_min"`
	GoWorkDirClean       bool     `json:"go_workdir_clean"`
	GoWorkDirMaxAgeH     float64  `json:"go_workdir_max_age_hours"`
	UVCachePrune         bool     `json:"uv_cache_prune"`
	ReniceBuilds         bool     `json:"renice_builds"`
	ReniceValue          int      `json:"renice_value"`
	RunawayTestMin       int      `json:"runaway_test_min"`
	RunawayTestGB        float64  `json:"runaway_test_gb"`
	WorktreeRepos        []string `json:"worktree_repos"`
	WorktreeCheckMin     int      `json:"worktree_check_min"`
	UptimeInfoDays       float64  `json:"uptime_info_days"`
	UptimeWarnDays       float64  `json:"uptime_warn_days"`
	UpdateCheck          bool     `json:"update_check"`
	ClaudeGoLimits       bool     `json:"claude_go_limits"`
	SpotlightCPUWarn     float64  `json:"spotlight_cpu_warn_pct"`
	GoCacheTrim          bool     `json:"go_cache_trim"`
	GoCacheDir           string   `json:"go_cache_dir"`
	GoCacheMaxGB         float64  `json:"go_cache_max_gb"`
	GoCacheProtectH      float64  `json:"go_cache_protect_hours"`
	SessionsWarn         int      `json:"sessions_warn"`
	SessionStaleHours    float64  `json:"session_stale_hours"`
	SessionTreeWarnGB    float64  `json:"session_tree_warn_gb"`
	BigDirs              []string `json:"big_dirs"`
}

func defaultConfig() Config {
	return Config{
		Language:             "auto",
		IntervalSec:          30,
		NotifyCooldownMin:    30,
		MemFreeWarnPct:       20,
		MemFreeCritPct:       10,
		SwapOutWarnMBps:      5,
		SwapOutCritMBps:      50,
		CompressWarnMBps:     300,
		CompressCritMBps:     1000,
		DockerIdleVMGB:       4,
		FseventsdWarnGB:      2,
		CPUIdleWarnPct:       15,
		CPUIdleCritPct:       5,
		DiskWarnGB:           40,
		DiskCritGB:           15,
		DiskETAWarnHours:     12,
		DockerReclaimGB:      10,
		DockerCtrMemPct:      85,
		DockerIdleCleanup:    true,
		DockerIdleCleanupMin: 15,
		GoWorkDirClean:       true,
		GoWorkDirMaxAgeH:     6,
		UVCachePrune:         true,
		ReniceBuilds:         true,
		ReniceValue:          10,
		RunawayTestMin:       30,
		RunawayTestGB:        3,
		WorktreeRepos:        nil,
		WorktreeCheckMin:     30,
		UptimeInfoDays:       14,
		UptimeWarnDays:       30,
		UpdateCheck:          true,
		SpotlightCPUWarn:     15,
		GoCacheTrim:          true,
		GoCacheDir:           "~/Library/Caches/go-build",
		GoCacheMaxGB:         40,
		GoCacheProtectH:      2,
		SessionsWarn:         12,
		SessionStaleHours:    48,
		SessionTreeWarnGB:    4,
		BigDirs: []string{
			"~/Library/Caches",
			"~/Library/Caches/go-build",
			"~/go/pkg/mod",
			"~/.claude/projects",
			"~/.npm",
			"~/Library/Developer",
		},
	}
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "own-utils", "config.json")
}

func loadConfig() Config {
	c := defaultConfig()
	b, err := os.ReadFile(configPath())
	if err != nil {
		return c
	}
	if err := json.Unmarshal(b, &c); err != nil {
		log.Printf("config unreadable, using defaults: %v", err)
		return defaultConfig()
	}
	if c.IntervalSec < 5 {
		c.IntervalSec = 5
	}
	return c
}
