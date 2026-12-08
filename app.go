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
	ctx := a.newScanContext()
	go func() {
		res, err := a.runScan(ctx, path, 0)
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

// RescanSummary is emitted on the "rescan:done" event when a folder re-analysis
// finishes. Applied is false if it was cancelled or the tree changed meanwhile.
type RescanSummary struct {
	ID         uint64        `json:"id"`
	Applied    bool          `json:"applied"`
	DeltaBytes int64         `json:"deltaBytes"` // new size - old size
	DeltaFiles int64         `json:"deltaFiles"`
	Root       *tree.NodeDTO `json:"root"` // updated scan root
	Denied     []string      `json:"denied"`
	DurationMs int64         `json:"durationMs"`
}

// RescanNode re-analyzes one folder of the current scan in the background and
// grafts the fresh result into the tree in place, without rescanning the whole
// disk. Progress streams via "scan:progress"; completion via "rescan:done";
// failures via "rescan:error". It cancels any scan already running.
func (a *App) RescanNode(id uint64) {
	path, idBase, gen, ok := a.store.RescanBase(id)
	if !ok {
		wruntime.EventsEmit(a.ctx, "rescan:error", "this folder is no longer in the scan")
		return
	}
	ctx := a.newScanContext()
	go func() {
		res, err := a.runScan(ctx, path, idBase)
		if err != nil {
			wruntime.EventsEmit(a.ctx, "rescan:error", err.Error())
			return
		}
		sum := RescanSummary{ID: id, Denied: res.Denied, DurationMs: res.Duration.Milliseconds()}
		if !res.Cancelled { // never graft a partial walk
			sum.DeltaBytes, sum.DeltaFiles, sum.Applied = a.store.Replace(id, gen, res.Root)
		}
		sum.Root = a.store.Root()
		wruntime.EventsEmit(a.ctx, "rescan:done", sum)
	}()
}

// newScanContext cancels any in-flight scan and returns a context for a new one.
func (a *App) newScanContext() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelScan != nil {
		a.cancelScan()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelScan = cancel
	return ctx
}

// runScan walks path, streaming throttled "scan:progress" events (~12 fps,
// never per-file). idBase > 0 makes node IDs start above it (for rescans).
func (a *App) runScan(ctx context.Context, path string, idBase uint64) (*scanner.Result, error) {
	sc := scanner.New(0)
	if idBase > 0 {
		sc.SetIDBase(idBase)
	}
	stop := make(chan struct{})
	defer close(stop)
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
	return sc.Scan(ctx, path)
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

// TrashResult reports the outcome of MoveToTrash.
type TrashResult struct {
	Failed     map[string]string `json:"failed"`     // path -> error message
	FreedBytes int64             `json:"freedBytes"` // bytes removed from the scan tree
	FreedFiles int64             `json:"freedFiles"` // files removed from the scan tree
	Root       *tree.NodeDTO     `json:"root"`       // updated root after removal
}

// MoveToTrash sends the given nodes to the trash, removes the successfully
// trashed ones from the in-memory scan tree (so sizes update without a rescan)
// and reports what was freed and what failed.
func (a *App) MoveToTrash(ids []uint64) TrashResult {
	res := TrashResult{Failed: map[string]string{}}
	for _, id := range ids {
		path, ok := a.store.PathOf(id)
		if !ok {
			continue // already gone, e.g. removed together with an ancestor
		}
		if err := actions.MoveToTrash(path); err != nil {
			res.Failed[path] = err.Error()
			continue
		}
		if b, f, ok := a.store.Remove(id); ok {
			res.FreedBytes += b
			res.FreedFiles += f
		}
	}
	res.Root = a.store.Root()
	return res
}
