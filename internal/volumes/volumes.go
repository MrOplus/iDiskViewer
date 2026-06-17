// Package volumes enumerates mounted disks/data sources that can be scanned.
// Any filesystem macOS has mounted (APFS, HFS+, NTFS, exFAT, network, FUSE, ...)
// shows up here as a mountpoint path, which is all the scanner needs.
package volumes

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/shirou/gopsutil/v3/disk"
)

// Volume describes one scannable data source.
type Volume struct {
	Name        string  `json:"name"`        // human label
	Mountpoint  string  `json:"mountpoint"`  // path to scan
	FSType      string  `json:"fsType"`      // apfs, hfs, ntfs, exfat, smbfs, ...
	Total       uint64  `json:"total"`       // bytes
	Free        uint64  `json:"free"`        // bytes
	Used        uint64  `json:"used"`        // bytes
	UsedPercent float64 `json:"usedPercent"` // 0..100
	Removable   bool    `json:"removable"`
	Network     bool    `json:"network"`
	IsRoot      bool    `json:"isRoot"` // the startup disk ("/")
}

// networkFS lists filesystem types we treat as network sources.
var networkFS = map[string]bool{
	"smbfs": true, "afpfs": true, "nfs": true, "webdav": true,
	"ftp": true, "fuse": true, "fuse.sshfs": true, "cifs": true,
}

// List returns the set of mounted volumes worth showing to the user, sorted
// with the startup disk first, then by descending capacity.
func List() ([]Volume, error) {
	parts, err := disk.Partitions(true)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	out := make([]Volume, 0, len(parts))
	for _, p := range parts {
		if !isInteresting(p.Mountpoint, p.Fstype) || seen[p.Mountpoint] {
			continue
		}
		seen[p.Mountpoint] = true

		v := Volume{
			Mountpoint: p.Mountpoint,
			FSType:     p.Fstype,
			Name:       displayName(p.Mountpoint),
			Network:    networkFS[p.Fstype],
			IsRoot:     p.Mountpoint == "/",
		}
		if u, err := disk.Usage(p.Mountpoint); err == nil {
			v.Total, v.Free, v.Used = u.Total, u.Free, u.Used
			v.UsedPercent = u.UsedPercent
		}
		if v.Total == 0 {
			continue // pseudo/empty mounts (devfs, map entries, etc.)
		}
		out = append(out, v)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].IsRoot != out[j].IsRoot {
			return out[i].IsRoot
		}
		return out[i].Total > out[j].Total
	})
	return out, nil
}

// isInteresting filters out system/pseudo mounts the user can't meaningfully scan.
func isInteresting(mount, fstype string) bool {
	if mount == "/" {
		return true
	}
	switch {
	case strings.HasPrefix(mount, "/System/Volumes/Data"):
		return true // the real data volume on modern macOS
	case strings.HasPrefix(mount, "/System/"),
		strings.HasPrefix(mount, "/dev"),
		strings.HasPrefix(mount, "/private/var/vm"),
		mount == "/private/var/folders":
		return false
	case strings.HasPrefix(mount, "/Volumes/"):
		return true // external/removable/network/disk-image mounts
	}
	switch fstype {
	case "devfs", "autofs", "kernfs", "procfs":
		return false
	}
	return false
}

// displayName produces a friendly label from a mountpoint.
func displayName(mount string) string {
	switch mount {
	case "/":
		return "Macintosh HD"
	case "/System/Volumes/Data":
		return "Macintosh HD — Data"
	}
	if base := filepath.Base(mount); base != "" && base != "/" {
		return base
	}
	return mount
}
