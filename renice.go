package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var buildProcNames = map[string]bool{
	"compile": true, "link": true, "asm": true, "cgo": true, "vet": true,
	"golangci-lint": true, "gopls": true,
}

// isBuildProc matches Go toolchain, test binary and linter processes.
func isBuildProc(comm string) bool {
	base := filepath.Base(comm)
	return buildProcNames[base] || strings.HasSuffix(base, ".test")
}

// reniceLoop lowers build and test priority so interactive apps stay responsive;
// raising nice needs no privileges, and lowering a higher value is refused.
func (m *Monitor) reniceLoop() {
	done := map[int]bool{}
	for {
		procs, err := listProcs()
		if err == nil {
			alive := make(map[int]bool, len(procs))
			for _, p := range procs {
				alive[p.PID] = true
				if !done[p.PID] && isBuildProc(p.Comm) {
					_ = syscall.Setpriority(syscall.PRIO_PROCESS, p.PID, m.cfg.ReniceValue)
					done[p.PID] = true
				}
			}
			for pid := range done {
				if !alive[pid] {
					delete(done, pid)
				}
			}
		}
		time.Sleep(10 * time.Second)
	}
}
