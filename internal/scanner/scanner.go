package scanner

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// macOS splits the startup disk into a read-only System volume ("/") and a Data
// volume mounted here. Firmlinks make the Data volume's contents appear under
// both, so a naive walk of "/" counts everything 2-3×. We allow the Data
// device (so firmlinks resolve) but skip this mirror path and dedup inodes.
const macDataVolume = "/System/Volumes/Data"

// Progress is a throttled snapshot of an in-flight scan, emitted to the UI.
type Progress struct {
	Files       int64  `json:"files"`
	Bytes       int64  `json:"bytes"`
	CurrentPath string `json:"currentPath"`
	Done        bool   `json:"done"`
}

// Result is the outcome of a completed scan.
type Result struct {
	Root      *FileNode
	Files     int64
	Bytes     int64
	Denied    []string // paths we could not read (permissions) -> "hidden space" hint
	Duration  time.Duration
	Cancelled bool
}

// Scanner performs a fast, parallel, cancellable walk of a directory tree,
// confined to the scanned volume(s) and free of double-counting.
type Scanner struct {
	nextID uint64 // hands out stable IDs; accessed atomically

	files atomic.Int64
	bytes atomic.Int64

	curPath atomic.Pointer[string] // most recently entered dir (best-effort, for UI)

	sem chan struct{} // bounds the number of directories read concurrently

	// allowedDev limits the walk to the scanned volume(s); a directory on any
	// other device (another mount, network share, snapshot) is skipped.
	allowedDev map[uint64]bool
	// skipPath holds absolute paths never to descend into (the macOS Data mirror).
	skipPath map[string]bool

	seenMu sync.Mutex
	seen   map[[2]uint64]bool // (dev,ino) of directories already walked

	deniedMu sync.Mutex
	denied   []string
}

// New returns a Scanner. concurrency <= 0 picks a default based on CPU count.
func New(concurrency int) *Scanner {
	if concurrency <= 0 {
		concurrency = runtime.NumCPU() * 2
	}
	return &Scanner{sem: make(chan struct{}, concurrency)}
}

// SetIDBase makes the scanner hand out IDs starting after base, so a partial
// rescan can be grafted into an existing tree without ID collisions. Call it
// before Scan.
func (s *Scanner) SetIDBase(base uint64) { atomic.StoreUint64(&s.nextID, base) }

// Snapshot returns the current live progress. Safe to call from any goroutine.
func (s *Scanner) Snapshot() Progress {
	cur := ""
	if p := s.curPath.Load(); p != nil {
		cur = *p
	}
	return Progress{Files: s.files.Load(), Bytes: s.bytes.Load(), CurrentPath: cur}
}

// markSeen records a directory's (dev,ino) and reports whether it is new. A
// directory reached a second time (via a firmlink or hard link) returns false
// and must be skipped so its bytes are counted only once.
func (s *Scanner) markSeen(dev, ino uint64) bool {
	key := [2]uint64{dev, ino}
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	if s.seen[key] {
		return false
	}
	s.seen[key] = true
	return true
}

// configureBoundaries decides which devices the walk may touch and which paths
// to skip, so a scan stays within its own volume and never double-counts.
func (s *Scanner) configureBoundaries(rootAbs string) {
	s.allowedDev = map[uint64]bool{}
	s.skipPath = map[string]bool{}
	s.seen = map[[2]uint64]bool{}

	addDev := func(path string) {
		if info, err := os.Lstat(path); err == nil {
			if dev, _, ok := idOf(info); ok {
				s.allowedDev[dev] = true
			}
		}
	}
	addDev(rootAbs)

	if runtime.GOOS == "darwin" {
		// Allow the Data volume's device (firmlinks point there) but skip the
		// literal mirror path unless it is itself what we were asked to scan.
		addDev(macDataVolume)
		if rootAbs != macDataVolume {
			s.skipPath[macDataVolume] = true
		}
	}
}

// Scan walks root to completion (or until ctx is cancelled) and returns the
// built tree. The walk parallelizes across directories via a bounded semaphore;
// when no slot is free a worker recurses synchronously, so concurrency is capped
// without ever deadlocking on a full queue.
func (s *Scanner) Scan(ctx context.Context, root string) (*Result, error) {
	start := time.Now()
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}

	s.configureBoundaries(abs)

	rootNode := &FileNode{
		ID:      atomic.AddUint64(&s.nextID, 1),
		Name:    abs,
		Path:    abs,
		IsDir:   info.IsDir(),
		ModTime: info.ModTime().Unix(),
	}
	if dev, ino, ok := idOf(info); ok {
		s.markSeen(dev, ino)
	}

	if rootNode.IsDir {
		var wg sync.WaitGroup
		wg.Add(1)
		s.walk(ctx, rootNode, &wg)
		wg.Wait()
	} else {
		rootNode.Size = diskSize(info)
		s.files.Add(1)
		s.bytes.Add(rootNode.Size)
	}

	rootNode.finalize()

	s.deniedMu.Lock()
	denied := append([]string(nil), s.denied...)
	s.deniedMu.Unlock()

	return &Result{
		Root:      rootNode,
		Files:     s.files.Load(),
		Bytes:     s.bytes.Load(),
		Denied:    denied,
		Duration:  time.Since(start),
		Cancelled: ctx.Err() != nil,
	}, nil
}

// walk reads dir's entries, builds child nodes, and recurses into subdirectories
// that pass the volume-boundary and dedup checks. It always calls wg.Done().
func (s *Scanner) walk(ctx context.Context, dir *FileNode, wg *sync.WaitGroup) {
	defer wg.Done()

	if ctx.Err() != nil {
		return
	}
	s.curPath.Store(&dir.Path)

	entries, err := os.ReadDir(dir.Path)
	if err != nil {
		if os.IsPermission(err) {
			s.deniedMu.Lock()
			s.denied = append(s.denied, dir.Path)
			s.deniedMu.Unlock()
		}
		return
	}

	dir.Children = make([]*FileNode, 0, len(entries))
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		child, recurse := s.makeNode(dir, e)
		if child == nil {
			continue
		}
		dir.Children = append(dir.Children, child)
		if !recurse {
			continue
		}

		wg.Add(1)
		select {
		case s.sem <- struct{}{}:
			go func(c *FileNode) {
				defer func() { <-s.sem }()
				s.walk(ctx, c, wg)
			}(child)
		default:
			s.walk(ctx, child, wg) // all workers busy: recurse inline
		}
	}
}

// makeNode turns a directory entry into a FileNode, recording file sizes and
// progress. The second return value is whether the directory should be walked:
// false for files, foreign-volume mounts, and already-seen (firmlinked) dirs —
// those are dropped from the tree entirely so nothing is double-counted.
func (s *Scanner) makeNode(parent *FileNode, e fs.DirEntry) (*FileNode, bool) {
	isDir := e.IsDir()
	path := filepath.Join(parent.Path, e.Name())

	var dev, ino uint64
	var haveID bool
	var modTime, size int64
	if info, err := e.Info(); err == nil {
		modTime = info.ModTime().Unix()
		if !isDir {
			size = diskSize(info) // actual on-disk footprint, like du/Finder
		}
		dev, ino, haveID = idOf(info)
	}

	if isDir && haveID {
		// Stay on the scanned volume(s); skip the macOS Data mirror; skip any
		// directory already reached via another path (firmlink / hard link).
		if len(s.allowedDev) > 0 && !s.allowedDev[dev] {
			return nil, false
		}
		if s.skipPath[path] {
			return nil, false
		}
		if !s.markSeen(dev, ino) {
			return nil, false
		}
	}

	n := &FileNode{
		ID:      atomic.AddUint64(&s.nextID, 1),
		Name:    e.Name(),
		Path:    path,
		IsDir:   isDir,
		ModTime: modTime,
		Parent:  parent,
	}
	if !isDir {
		n.Size = size
		s.files.Add(1)
		s.bytes.Add(size)
	}
	return n, isDir
}
