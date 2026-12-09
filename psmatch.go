//go:build !windows

package main

import (
	"path/filepath"
	"strings"
)

// psListHas reports whether the output of `ps -axo comm=` (one command per line) lists the program.
// path is the program path as given; abs is the same path with symlinks resolved.
func psListHas(out, path, abs string) bool {
	base := filepath.Base(abs)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if line == abs || line == path {
			return true
		}
		if !strings.Contains(line, "/") { // some systems list only the bare command name
			if line == base {
				return true
			}
			continue
		}
		// The listed path may reach the same file through a symlink (on macOS /var is /private/var).
		if filepath.Base(line) == base {
			if r, err := filepath.EvalSymlinks(line); err == nil && r == abs {
				return true
			}
		}
	}
	return false
}
