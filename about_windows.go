//go:build windows

package main

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var releaseVersion string

var appTitle = "Photo Lite Fast " + strings.TrimSpace(releaseVersion)
const authorRepo = "https://github.com/javibravo-vfx/PhotoLiteFast"

// No network access or persistent state unless the user opens the link.
func showAbout() {
	text := appTitle + "\nby Javi Bravo\n\nPortable image viewer & VFX review\n\nGitHub — Photo Lite Fast\n" + authorRepo + "\n\nOpen GitHub in your browser?"
	// MB_YESNO | MB_ICONINFORMATION | MB_DEFBUTTON2 (No).
	if call(user, "MessageBoxW", hwnd, u(text), u("About Photo Lite Fast"), 0x4|0x40|0x100) != 6 {
		return
	}
	// ShellExecuteW returns a value greater than 32 on success.
	if call(shell, "ShellExecuteW", hwnd, u("open"), u(authorRepo), 0, 0, 1) <= 32 {
		call(user, "MessageBoxW", hwnd, u("Could not open the browser.\n"+authorRepo), u("About Photo Lite Fast"), 0x30)
	}
}
