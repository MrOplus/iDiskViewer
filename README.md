# DiskViewer

A cross-platform, DaisyDisk-style disk-space analyzer with a CleanMyMac-inspired
animated UI. A fast parallel **Go** scanning core is paired with a **React/TypeScript**
frontend rendered in the OS-native webview via [Wails v2](https://wails.io).

![DiskViewer: interactive sunburst of a scanned disk](docs/screenshots/overview.jpg)

## Screenshots

| Scanning | Collector & context menu |
| --- | --- |
| ![Live scan progress](docs/screenshots/scanning.jpg) | ![Right-click actions and the Collector tray](docs/screenshots/collector.jpg) |

| Re-analyze a folder |
| --- |
| ![Re-analyzing a single folder in place](docs/screenshots/rescan.jpg) |

<sub>Screenshots use synthetic demo data.</sub>

## Features (v1)

- **Scan any mounted volume** — internal/external/removable disks, network mounts
  (SMB/AFP/NFS), disk images and FUSE filesystems all appear as scannable disks.
- **Fast parallel scanner** — a bounded worker pool walks directories concurrently;
  the full tree is held in Go memory and the UI fetches it one pruned level at a time,
  so multi-million-file disks stay responsive.
- **Animated radial sunburst** — the DaisyDisk signature: rings = depth, angle = size.
  Hover to inspect, click a folder to zoom in, click the center hub (or `Esc`/`Backspace`)
  to go back up. An "Other small items" sliver accounts for pruned/remainder space.
- **Live progress** — file count, bytes and current path stream in while scanning.
- **Collector + Trash** — drop items into the collector and move them to the Trash
  (reversible). The chart, totals and a "Freed" badge update immediately, without a
  rescan. The collector can be collapsed to a compact pill so it stays out of the way.
- **Re-analyze a folder** — rescan just one folder (toolbar, right-click menu or details
  panel) to pick up changes made outside the app; the result is grafted into the
  existing tree in place, with progress and cancel.
- **Live disk usage** — the sidebar's capacity bars refresh after trashing, after each
  scan and whenever the window regains focus.
- **Reveal in Finder**, a right-click actions menu and a details panel for any segment.
- **Hidden-space hint** — unreadable locations are counted and surfaced with a
  "Grant Full Disk Access" suggestion.

## Architecture

```
main.go / app.go        Wails bootstrap + bound methods (callable from JS) + scan events
internal/scanner        FileNode tree + parallel, cancellable walker with live progress
internal/volumes        mounted-disk enumeration (gopsutil) + capacity/usage
internal/tree           keeps the scanned tree in Go; serves lazy NodeDTO / pruned subtrees
internal/actions        reveal-in-finder + move-to-trash
frontend/src            React UI: Sidebar, ScanProgress, Sunburst (canvas+d3), DetailPanel,
                        Breadcrumb, Collector; zustand state; typed api.ts over Wails bindings
```

The frontend never receives the whole tree. The Go `tree.Store` hands out small
DTOs keyed by node ID, and `GetSubtree` returns several pruned sunburst rings in a
single call. This is the key decision that keeps huge scans fast.

## Develop

```bash
wails dev      # hot-reloading dev build (Go + Vite)
```

## Build

```bash
wails build    # -> build/bin/DiskViewer.app
```

## Test

```bash
go test ./internal/...
```

## Roadmap (designed-for, not yet in v1)

- macOS `getattrlistbulk` cgo fast-path for even faster scans.
- Native QuickLook preview (Space key).
- Hidden-space tooling: APFS snapshot + purgeable-space detection/deletion.
- **Cloud scan** (Dropbox / Google Drive / OneDrive / Box) via an embedded `rclone`.
- Windows/Linux verification pass (core is already OS-agnostic).
