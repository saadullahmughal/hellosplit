//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// isRunning reports whether a process started from the same program file is running.
// Linux: compares /proc/<pid>/exe (exact path, no name-length limit).
// macOS/BSD: compares the full command path (or the bare name where only that is available).
func isRunning(path string) bool {
	abs := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		abs = r
	}
	if runtime.GOOS == "linux" {
		entries, err := os.ReadDir("/proc")
		if err != nil {
			return false
		}
		for _, e := range entries {
			n := e.Name()
			if n == "" || n[0] < '0' || n[0] > '9' {
				continue
			}
			target, err := os.Readlink("/proc/" + n + "/exe")
			if err != nil {
				continue
			}
			if strings.TrimSuffix(target, " (deleted)") == abs {
				return true
			}
		}
		return false
	}
	out, err := exec.Command("ps", "-axo", "comm=").Output()
	if err != nil {
		return false
	}
	base := filepath.Base(abs)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == abs || (line != "" && !strings.Contains(line, "/") && line == base) {
			return true
		}
	}
	return false
}
