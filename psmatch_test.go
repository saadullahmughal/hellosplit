//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPsListHas(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	os.Mkdir(real, 0o755)
	prog := filepath.Join(real, "myprog")
	os.WriteFile(prog, []byte("x"), 0o755)
	link := filepath.Join(dir, "link") // like /var -> /private/var on macOS
	if err := os.Symlink(real, link); err != nil {
		t.Skip("cannot create symlinks here")
	}
	abs, _ := filepath.EvalSymlinks(prog)

	cases := []struct {
		name string
		out  string
		want bool
	}{
		{"exact resolved path", "/sbin/launchd\n" + abs + "\n", true},
		{"listed through a symlink (the macOS failure)", "/sbin/launchd\n" + filepath.Join(link, "myprog") + "\n", true},
		{"the path as given", prog + "\n", true},
		{"bare command name only", "launchd\nmyprog\n", true},
		{"a different program with the same name elsewhere", "/usr/bin/myprog\n", false},
		{"not listed at all", "/sbin/launchd\n/usr/bin/ssh\n", false},
		{"empty output", "", false},
	}
	for _, c := range cases {
		if got := psListHas(c.out, prog, abs); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
