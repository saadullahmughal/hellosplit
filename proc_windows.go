//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// isRunning reports whether a process with the same program file name is running.
// It walks the process list directly, so long names are not cut short.
func isRunning(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(snap)
	var pe syscall.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := syscall.Process32First(snap, &pe); err != nil {
		return false
	}
	for {
		if strings.ToLower(syscall.UTF16ToString(pe.ExeFile[:])) == name {
			return true
		}
		if err := syscall.Process32Next(snap, &pe); err != nil {
			return false
		}
	}
}
