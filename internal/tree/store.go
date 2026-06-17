// Package tree holds a completed scan in Go memory and serves it to the frontend
// one level at a time. A full disk is millions of nodes — far too many to ship to
// the webview at once — so the UI navigates by node ID and fetches children lazily.
package tree

import (
	"DiskViewer/internal/scanner"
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
}

func New() *Store {
	return &Store{index: map[uint64]*scanner.FileNode{}}
}

// Load replaces the current tree with root and rebuilds the ID index.
func (s *Store) Load(root *scanner.FileNode) {
	idx := make(map[uint64]*scanner.FileNode)
	var add func(n *scanner.FileNode)
	add = func(n *scanner.FileNode) {
		idx[n.ID] = n
		for _, c := range n.Children {
			add(c)
		}
	}
	if root != nil {
		add(root)
	}
	s.mu.Lock()
	s.root, s.index = root, idx
	s.mu.Unlock()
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
