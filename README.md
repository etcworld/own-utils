# own-utils

macOS menu bar app (`~/Applications/OwnUtils.app`) that watches a machine running many
parallel Claude Code sessions and acts before resources run out.

**Alerts** (menu bar colour + notification; clicking a suggestion copies its command):

- RAM, swap-out rate, memory compression rate, CPU usage (measured idle time, sustained; load
  average is shown but not alerted on, since macOS counts threads waiting on I/O in it)
- Disk free space and a fill-rate ETA
- Docker: unresponsive daemon, idle VM holding RAM, container memory
- `fseventsd` growing abnormally
- Claude sessions by name (from `~/.claude/sessions/<pid>.json`): count, idle time, process-tree memory
- Runaway Go tests (long or memory-heavy), with the session that started them
- Worktrees whose pull request is merged or closed, with the `git worktree remove` command
- Spotlight indexing load, with the folders behind it and how to exclude them

**Automatic maintenance** (each can be switched off in the config):
The "Recent cleanups" submenu shows what each cleanup freed today.


- Go build cache kept under a size cap, least recently used entries first
- Go work dirs left in `$TMPDIR` by killed builds removed after 6 hours
- Docker cleanup after 15 idle minutes: stopped containers, dangling images, anonymous
  volumes, build cache; tagged images are never removed
- Daily `uv cache prune`
- Build and test processes reniced to 10 so interactive apps stay responsive
- Optional Go limits for Claude sessions (`-p` and `GOMAXPROCS` in `~/.claude/settings.json`)

Updates: once installed with `make install`, the app checks the repository it was built from for a
newer release and offers a one-click update in the menu.

Notifications use `terminal-notifier` when installed (`brew install terminal-notifier`),
otherwise `osascript`.

    make status      # one-off report in the terminal
    make install     # build OwnUtils.app and start it at login (launchd agent com.own-utils)
    make restart     # rebuild the app and restart the running agent
    make log         # follow ~/Library/Logs/own-utils.log
    make uninstall

Thresholds: `bin/own-utils config` prints the defaults; put overrides in
`~/.config/own-utils/config.json`.

Language: the menu and notifications are in English or Turkish. `"language": "auto"` (default)
follows the first macOS preferred language; set `"en"` or `"tr"` to pin it, or override with
`OWN_UTILS_LANG=en`. Worktree suggestions need `"worktree_repos": ["~/path/to/repo"]` and the
`gh` CLI.

MIT licensed, see `LICENSE`.
