// Package tree holds a completed scan in Go memory and serves it to the frontend
// one level at a time. A full disk is millions of nodes — far too many to ship to
// the webview at once — so the UI navigates by node ID and fetches children lazily.
package tree

import (
	"DiskViewer/internal/scanner"
	"sort"
	"sync"
)

// NodeDTO is the small, JSON-friendly shape sent to the frontend. It deliberately
// omits Children and Parent; the UI asks for children on demand by ID.
type NodeDTO struct {
	ID         uint64  `json:"id"`
	Name       string  `json:"name"`
	Path       string  `json:"path"`
	Size       int64   `json:"size"`
	IsDir      bool    `json:"isDir"`
	ModTime    int64   `json:"modTime"`
	ChildCount int     `json:"childCount"`
	Percent    float64 `json:"percent"` // share of parent size, 0..100
}

// TreeNode is a nested DTO: a NodeDTO plus its (possibly pruned) children. Used
// to ship several sunburst rings to the UI in a single call.
type TreeNode struct {
	NodeDTO
	Children []*TreeNode `json:"children,omitempty"`
}

// Store indexes a scanned tree by node ID for O(1) lookup from bound methods.
type Store struct {
	mu    sync.RWMutex
	root  *scanner.FileNode
	index map[uint64]*scanner.FileNode
	maxID uint64 // highest ID ever indexed; rescans allocate above it
	gen   uint64 // bumped on every Load, to detect stale rescans
}

func New() *Store {
	return &Store{index: map[uint64]*scanner.FileNode{}}
}

// Load replaces the current tree with root and rebuilds the ID index.
func (s *Store) Load(root *scanner.FileNode) {
	idx := make(map[uint64]*scanner.FileNode)
	var maxID uint64
	if root != nil {
		maxID = indexInto(idx, root)
	}
	s.mu.Lock()
	s.root, s.index, s.maxID = root, idx, maxID
	s.gen++
	s.mu.Unlock()
}

// indexInto adds n and its descendants to idx and returns the largest ID seen.
func indexInto(idx map[uint64]*scanner.FileNode, n *scanner.FileNode) uint64 {
	idx[n.ID] = n
	max := n.ID
	for _, c := range n.Children {
		if m := indexInto(idx, c); m > max {
			max = m
		}
	}
	return max
}

// RescanBase reports what a partial rescan needs: the node's path, an ID floor
// for the new scanner, and the store generation to pass back to Replace.
func (s *Store) RescanBase(id uint64) (path string, idBase uint64, gen uint64, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := s.index[id]
	if n == nil || !n.IsDir {
		return "", 0, 0, false
	}
	return n.Path, s.maxID, s.gen, true
}

// Replace swaps the subtree of node id for fresh, a re-scan of the same path.
// The node keeps its ID (so the UI's focus/breadcrumb stay valid); its
// descendants get fresh's IDs. Ancestor sizes are adjusted by the difference
// and re-sorted. It fails if the tree was reloaded since RescanBase (gen
// mismatch) or the node no longer exists.
func (s *Store) Replace(id uint64, gen uint64, fresh *scanner.FileNode) (deltaBytes, deltaFiles int64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.index[id]
	if old == nil || gen != s.gen || fresh == nil {
		return 0, 0, false
	}

	oldFiles := s.dropLocked(old)
	fresh.ID, fresh.Name, fresh.Parent = old.ID, old.Name, old.Parent

	parent := old.Parent
	if parent == nil {
		s.root = fresh
	} else {
		for i, c := range parent.Children {
			if c == old {
				parent.Children[i] = fresh
				break
			}
		}
	}
	for _, c := range fresh.Children {
		c.Parent = fresh
	}
	if m := indexInto(s.index, fresh); m > s.maxID {
		s.maxID = m
	}

	deltaBytes = fresh.Size - old.Size
	adjustFrom(parent, deltaBytes)
	return deltaBytes, countFiles(fresh) - oldFiles, true
}

// dropLocked removes n's subtree from the index and returns its file count.
func (s *Store) dropLocked(n *scanner.FileNode) int64 {
	var files int64
	if !n.IsDir {
		files = 1
	}
	delete(s.index, n.ID)
	for _, c := range n.Children {
		files += s.dropLocked(c)
	}
	return files
}

// adjustFrom adds delta to p and each of its ancestors, re-sorting every
// level's children largest-first since one child's size changed. A nil p (the
// changed node was the root) is a no-op.
func adjustFrom(p *scanner.FileNode, delta int64) {
	for ; p != nil; p = p.Parent {
		p.Size += delta
		if p.Size < 0 {
			p.Size = 0
		}
		kids := p.Children
		sort.SliceStable(kids, func(i, j int) bool { return kids[i].Size > kids[j].Size })
	}
}

func countFiles(n *scanner.FileNode) int64 {
	if !n.IsDir {
		return 1
	}
	var f int64
	for _, c := range n.Children {
		f += countFiles(c)
	}
	return f
}

// Root returns the DTO for the tree root, or nil if nothing is loaded.
func (s *Store) Root() *NodeDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.root == nil {
		return nil
	}
	return toDTO(s.root, s.root.Size)
}

// Children returns the direct children of the node with the given ID, already
// sorted largest-first, each annotated with its percentage of the parent.
func (s *Store) Children(id uint64) []NodeDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := s.index[id]
	if n == nil {
		return nil
	}
	out := make([]NodeDTO, 0, len(n.Children))
	for _, c := range n.Children {
		out = append(out, *toDTO(c, n.Size))
	}
	return out
}

// Path returns the chain of DTOs from the root down to the given node
// (inclusive), for breadcrumb rendering.
func (s *Store) Path(id uint64) []NodeDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := s.index[id]
	if n == nil {
		return nil
	}
	var chain []NodeDTO
	for p := n; p != nil; p = p.Parent {
		parentSize := p.Size
		if p.Parent != nil {
			parentSize = p.Parent.Size
		}
		chain = append([]NodeDTO{*toDTO(p, parentSize)}, chain...)
	}
	return chain
}

// Subtree returns the focus node and a pruned nested copy of its descendants,
// suitable for rendering a multi-ring sunburst in one round-trip. Pruning rules:
//   - go at most maxDepth rings deep,
//   - skip any node smaller than minFraction of the focus node's size (it would
//     be a sub-pixel sliver anyway),
//   - stop adding nodes once maxNodes is reached (largest-first, so the biggest
//     contributors always make the cut).
func (s *Store) Subtree(id uint64, maxDepth int, minFraction float64, maxNodes int) *TreeNode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	focus := s.index[id]
	if focus == nil {
		return nil
	}
	minBytes := int64(float64(focus.Size) * minFraction)
	budget := maxNodes

	var build func(n *scanner.FileNode, parentSize int64, depth int) *TreeNode
	build = func(n *scanner.FileNode, parentSize int64, depth int) *TreeNode {
		budget--
		dto := &TreeNode{NodeDTO: *toDTO(n, parentSize)}
		if depth >= maxDepth || !n.IsDir {
			return dto
		}
		for _, c := range n.Children {
			if budget <= 0 || c.Size < minBytes {
				break // children are largest-first, so the rest are smaller too
			}
			dto.Children = append(dto.Children, build(c, n.Size, depth+1))
		}
		return dto
	}
	return build(focus, focus.Size, 0)
}

// NodeByID returns the raw node (used by actions that need the filesystem path).
func (s *Store) PathOf(id uint64) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if n := s.index[id]; n != nil {
		return n.Path, true
	}
	return "", false
}

// Remove detaches the node with the given ID (and its whole subtree) from the
// tree, after the item was deleted/trashed on disk. Ancestor sizes are reduced
// and re-sorted so the chart reflects the freed space without a rescan. It
// returns the bytes and file count that were removed; ok is false if the node is
// unknown (e.g. already removed along with an ancestor) or is the root.
func (s *Store) Remove(id uint64) (bytes int64, files int64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.index[id]
	if n == nil || n.Parent == nil {
		return 0, 0, false
	}

	files = s.dropLocked(n)

	// Detach from the parent.
	parent := n.Parent
	for i, c := range parent.Children {
		if c == n {
			parent.Children = append(parent.Children[:i], parent.Children[i+1:]...)
			break
		}
	}
	n.Parent = nil

	// Shrink every ancestor and keep siblings largest-first.
	bytes = n.Size
	adjustFrom(parent, -bytes)
	return bytes, files, true
}

func toDTO(n *scanner.FileNode, parentSize int64) *NodeDTO {
	pct := 0.0
	if parentSize > 0 {
		pct = float64(n.Size) / float64(parentSize) * 100
	}
	return &NodeDTO{
		ID:         n.ID,
		Name:       n.Name,
		Path:       n.Path,
		Size:       n.Size,
		IsDir:      n.IsDir,
		ModTime:    n.ModTime,
		ChildCount: len(n.Children),
		Percent:    pct,
	}
}
