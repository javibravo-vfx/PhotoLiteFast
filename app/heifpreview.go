package main

import (
	"path/filepath"
	"strings"
)

func isHEIFPhoto(path string) bool {
	ext := filepath.Ext(path)
	return strings.EqualFold(ext, ".heif") || strings.EqualFold(ext, ".heic")
}
