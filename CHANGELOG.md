# Changelog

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
