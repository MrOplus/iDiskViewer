//go:build darwin || linux

package scanner

import (
	"io/fs"
	"syscall"
)

// idOf returns the (device, inode) identity of a filesystem entry. This is used
// to (a) keep a scan within its own volume(s) and (b) dedup directories reached
// via more than one path (macOS firmlinks, hard links), which would otherwise be
// counted multiple times.
func idOf(info fs.FileInfo) (dev uint64, ino uint64, ok bool) {
	st, k := info.Sys().(*syscall.Stat_t)
	if !k || st == nil {
		return 0, 0, false
	}
	return uint64(st.Dev), uint64(st.Ino), true
}

// diskSize returns the actual on-disk footprint of an entry (allocated blocks ×
// 512), matching what `du` and Finder report. This is what users expect: it
// counts only the space truly occupied, so sparse files and APFS copy-on-write
// clones aren't over-counted the way logical (info.Size) sizes would be.
func diskSize(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		return int64(st.Blocks) * 512
	}
	return info.Size()
}
