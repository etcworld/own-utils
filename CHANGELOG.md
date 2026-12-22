# Changelog

## v0.5.0

- Spotlight check: when Spotlight (`mds`, `mds_stores`, `mdworker`) stays above
  `spotlight_cpu_warn_pct` (15) for about 6 minutes, the app samples 20 seconds of file changes
  system-wide, finds the busiest folders Spotlight indexes and names them in an alert. Each has an
  action that copies the path and opens Spotlight privacy settings, and the alert states the effect
  of excluding a folder. `own-utils spotlight` runs the same check from the terminal.
- Cleanup history is saved to `~/Library/Application Support/own-utils/cleanups.json`, so
  restarts and updates keep the "Recent cleanups" list and today's total.
- `make install` waits for the old agent to exit and retries `launchctl bootstrap`, which could
  fail with error 5 right after `bootout` and leave the app stopped after an update.
- Go limits for Claude: a menu checkbox manages `env.GOFLAGS` (`-p`) and `env.GOMAXPROCS` in
  `~/.claude/settings.json`, set to a third of the cores (at least 2). Every other setting is kept;
  turning it off removes only these two. Off by default (`claude_go_limits`).

## v0.4.0

- Update check: the app looks for a newer `vX.Y.Z` tag on the origin of the checkout it was built
  from, at start and every 6 hours, and notifies once per version. The menu then shows an update
  item; clicking it runs `git pull --ff-only && make install` and the app restarts. A checkout
  with uncommitted changes is left alone. `update_check: false` turns it off. CLI:
  `own-utils version`, `own-utils check-update`, `own-utils update`.
- Language menu: "🌐 Language" switches between Automatic, Türkçe and English; the choice is saved
  to `config.json` (other keys kept) and the app restarts in the new language.
- Folder sizes skip `com.apple.*` folders, so the app no longer triggers the macOS media library
  privacy prompt (`~/Library/Caches` holds Apple Music caches).
- Uptime alert: info after 14 days without a restart, a warning after 30 (`uptime_info_days`,
  `uptime_warn_days`), notified at most once a day.
- "Recent cleanups" submenu with today's total and the last 10 cleanups; it replaces the
  "cleaned today" line. Go build cache trims are now counted (v0.3.0 missed them).

## v0.3.0

- CPU alert uses measured CPU idle time (`cpu_idle_warn_pct`, `cpu_idle_crit_pct`) instead of
  load average, which macOS inflates with threads waiting on I/O. `load_warn_ratio` and
  `load_crit_ratio` are no longer read.
- Docker VM memory alert sums the bytes containers use against the VM total; it used to add up
  per-container percentages, which are relative to each container's own limit. The alert lists
  the five largest containers.
- The menu shows how much the Go build cache, Go work dir and Docker cleanups freed today.

## v0.2.0

- English and Turkish UI with a `language` setting.
- MIT license.

## v0.1.0

- First release: menu bar monitor, alerts and automatic maintenance.
