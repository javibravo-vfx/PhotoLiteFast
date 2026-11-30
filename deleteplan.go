package main

import (
	"path/filepath"
	"strings"
)

// Remove only the requested path; retain the next image, or the previous at EOF.
func afterDelete(paths []string, path string) ([]string, int) {
	out := make([]string, 0, len(paths))
	next := -1
	for _, p := range paths {
		if strings.EqualFold(p, path) {
			if next < 0 {
				next = len(out)
			}
			continue
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return out, -1
	}
	if next < 0 {
		return out, -1
	}
	if next >= len(out) {
		next = len(out) - 1
	}
	return out, next
}

// A scan can complete while recycle jobs are pending or already completed.
// Keep those stale paths out of the freshly scanned list.
func filterDeletedPaths(paths []string, excluded, pending map[string]bool) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		key := strings.ToLower(filepath.Clean(p))
		if !excluded[key] && !pending[key] {
			out = append(out, p)
		}
	}
	return out
}
