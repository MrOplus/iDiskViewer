package main

import (
	"context"
	"sync"
	"time"

	"DiskViewer/internal/actions"
	"DiskViewer/internal/scanner"
	"DiskViewer/internal/tree"
	"DiskViewer/internal/volumes"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the Wails-bound application. Its exported methods are callable from JS;
// long-running work streams back to the UI as events.
type App struct {
	ctx   context.Context
	store *tree.Store

	mu         sync.Mutex
	cancelScan context.CancelFunc // cancels the in-flight scan, if any
}

func NewApp() *App {
	return &App{store: tree.New()}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// ScanSummary is emitted on the "scan:done" event when a scan finishes.
type ScanSummary struct {
	Root       *tree.NodeDTO `json:"root"`
	Files      int64         `json:"files"`
	Bytes      int64         `json:"bytes"`
	Denied     []string      `json:"denied"`
	DurationMs int64         `json:"durationMs"`
	Cancelled  bool          `json:"cancelled"`
}

// ListVolumes returns the mounted, scannable disks/data sources.
func (a *App) ListVolumes() ([]volumes.Volume, error) {
	return volumes.List()
}

// StartScan kicks off a scan of path in the background. Progress is streamed via
// "scan:progress"; completion via "scan:done"; failures via "scan:error".
func (a *App) StartScan(path string) {
	// Cancel any scan already running.
	a.mu.Lock()
	if a.cancelScan != nil {
		a.cancelScan()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelScan = cancel
	a.mu.Unlock()

	go func() {
		sc := scanner.New(0)

		// Throttled progress pump (~12 fps) — cheap, never per-file.
		stop := make(chan struct{})
		go func() {
			ticker := time.NewTicker(80 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					wruntime.EventsEmit(a.ctx, "scan:progress", sc.Snapshot())
				}
			}
		}()

		res, err := sc.Scan(ctx, path)
		close(stop)
		if err != nil {
			wruntime.EventsEmit(a.ctx, "scan:error", err.Error())
			return
		}

		a.store.Load(res.Root)
		wruntime.EventsEmit(a.ctx, "scan:done", ScanSummary{
			Root:       a.store.Root(),
			Files:      res.Files,
			Bytes:      res.Bytes,
			Denied:     res.Denied,
			DurationMs: res.Duration.Milliseconds(),
			Cancelled:  res.Cancelled,
		})
	}()
}

// CancelScan stops the in-flight scan, if any.
func (a *App) CancelScan() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelScan != nil {
		a.cancelScan()
	}
}

// GetRoot returns the root of the most recently completed scan.
func (a *App) GetRoot() *tree.NodeDTO { return a.store.Root() }

// GetChildren returns the direct children of a node, largest-first.
func (a *App) GetChildren(id uint64) []tree.NodeDTO { return a.store.Children(id) }

// GetPath returns the breadcrumb chain from root to the given node.
func (a *App) GetPath(id uint64) []tree.NodeDTO { return a.store.Path(id) }

// GetSubtree returns the focus node plus several pruned rings of descendants in
// one call, for rendering the sunburst. See tree.Store.Subtree for pruning rules.
func (a *App) GetSubtree(id uint64) *tree.TreeNode {
	return a.store.Subtree(id, 6, 0.0015, 4000)
}

// RevealInFinder opens the file manager with the given node selected.
func (a *App) RevealInFinder(id uint64) error {
	path, ok := a.store.PathOf(id)
	if !ok {
		return nil
	}
	return actions.RevealInFinder(path)
}

// MoveToTrash sends the given nodes to the trash and returns the paths it could
// not trash (path -> error message).
func (a *App) MoveToTrash(ids []uint64) map[string]string {
	failed := map[string]string{}
	for _, id := range ids {
		path, ok := a.store.PathOf(id)
		if !ok {
			continue
		}
		if err := actions.MoveToTrash(path); err != nil {
			failed[path] = err.Error()
		}
	}
	return failed
}
