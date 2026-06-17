// Package actions implements the user-facing operations on scanned items:
// revealing in the file manager and moving to the trash (reversible by design).
package actions

import (
	"fmt"
	"os/exec"
	"runtime"
)

// RevealInFinder opens the platform file manager with the item selected.
func RevealInFinder(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Run()
	case "windows":
		return exec.Command("explorer", "/select,", path).Run()
	default:
		// Best-effort on Linux: open the containing directory.
		return exec.Command("xdg-open", path).Run()
	}
}

// MoveToTrash sends a file or directory to the OS trash rather than deleting it
// outright, so the operation stays reversible.
func MoveToTrash(path string) error {
	switch runtime.GOOS {
	case "darwin":
		// Finder's "delete" puts the item in the Trash with full undo support.
		script := fmt.Sprintf(`tell application "Finder" to delete (POSIX file %q as alias)`, path)
		out, err := exec.Command("osascript", "-e", script).CombinedOutput()
		if err != nil {
			return fmt.Errorf("trash failed: %s: %w", string(out), err)
		}
		return nil
	default:
		return fmt.Errorf("move to trash not yet supported on %s", runtime.GOOS)
	}
}
