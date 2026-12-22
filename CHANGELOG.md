# Changelog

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
