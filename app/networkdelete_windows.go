//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"syscall"
)

// Only explicitly identified network paths are eligible for confirmed permanent
// deletion. This includes SMB mappings to this computer as well as remote NAS.
func isNetworkDeletePath(path string) bool {
	return isNetworkPath(path, func(root string) uint32 {
		return uint32(call(kernel, "GetDriveTypeW", u(root)))
	})
}

func isNetworkPath(path string, driveType func(string) uint32) bool {
	p := strings.ReplaceAll(path, "/", "\\")
	upper := strings.ToUpper(p)
	if strings.HasPrefix(upper, "\\\\?\\UNC\\") {
		return true
	}
	if strings.HasPrefix(upper, "\\\\") && !strings.HasPrefix(upper, "\\\\?\\") && !strings.HasPrefix(upper, "\\\\.\\") {
		return true
	}
	volume := filepath.VolumeName(p)
	return volume != "" && driveType(strings.TrimRight(volume, "\\") + "\\") == 4 // DRIVE_REMOTE
}

// DeleteFileW cannot remove directories. Use extended absolute paths so a
// long network filename works even without the OS long-path policy.
func deleteNetworkFile(path string) error {
	p := filepath.Clean(path)
	if !strings.HasPrefix(p, "\\\\?\\") && !strings.HasPrefix(p, "\\\\.\\") && filepath.IsAbs(p) {
		if strings.HasPrefix(p, "\\\\") {
			p = "\\\\?\\UNC\\" + p[2:]
		} else {
			p = "\\\\?\\" + p
		}
	}
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	return syscall.DeleteFile(name)
}
