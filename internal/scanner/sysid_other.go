//go:build !darwin && !linux

package scanner

import "io/fs"

// idOf is unavailable on this platform; volume-boundary and dedup logic are
// simply skipped (the walk proceeds without them).
func idOf(info fs.FileInfo) (dev uint64, ino uint64, ok bool) {
	return 0, 0, false
}

// diskSize falls back to the logical size where allocated-block info is
// unavailable (e.g. Windows).
func diskSize(info fs.FileInfo) int64 {
	return info.Size()
}
