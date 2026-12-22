package main

import (
	"fmt"
	"log"
	"strings"
	"time"
)

// Tagged images stay: re-pulling them from a private registry costs a login and
// a download. Volume prune removes only anonymous volumes no container uses.
var dockerCleanupCmds = [][]string{
	{"container", "prune", "-f"},
	{"image", "prune", "-f"},
	{"volume", "prune", "-f"},
	{"builder", "prune", "-f"},
}

// reclaimedGB reads the "Total reclaimed space: 1.2GB" line prune prints.
func reclaimedGB(out string) float64 {
	for _, l := range lines(out) {
		if v, ok := strings.CutPrefix(l, "Total reclaimed space:"); ok {
			return parseDockerSize(strings.TrimSpace(v))
		}
	}
	return 0
}

func runDockerCleanup() (float64, error) {
	var total float64
	for _, args := range dockerCleanupCmds {
		out, err := run(2*time.Minute, "docker", args...)
		if err != nil {
			return total, fmt.Errorf("docker %s: %w", strings.Join(args, " "), err)
		}
		total += reclaimedGB(out)
	}
	return total, nil
}

// dockerIdleLoop cleans Docker after DockerIdleCleanupMin minutes without a
// running container, once per idle period and again every 6 idle hours.
func (m *Monitor) dockerIdleLoop() {
	idleFor := time.Duration(m.cfg.DockerIdleCleanupMin) * time.Minute
	var idleSince, cleaned time.Time
	for {
		time.Sleep(time.Minute)
		s, _ := m.current()
		if !s.Docker.Responsive || len(s.Docker.Containers) > 0 {
			idleSince, cleaned = time.Time{}, time.Time{}
			continue
		}
		if idleSince.IsZero() {
			idleSince = s.At
		}
		if time.Since(idleSince) < idleFor || (!cleaned.IsZero() && time.Since(cleaned) < 6*time.Hour) {
			continue
		}
		gb, err := runDockerCleanup()
		cleaned = time.Now()
		if err != nil {
			log.Printf("docker cleanup: %v", err)
			continue
		}
		log.Printf("docker cleanup: %.2f GB", gb)
		m.recordCleanup("docker", gb)
		if gb >= 0.1 {
			notify(T("🐳 Docker temizlendi", "🐳 Docker cleaned"), fmt.Sprintf(T("%.1f GB boşaldı (durmuş container, etiketsiz imaj, isimsiz volume, build cache)", "%.1f GB freed (stopped containers, dangling images, anonymous volumes, build cache)"), gb))
		}
	}
}
