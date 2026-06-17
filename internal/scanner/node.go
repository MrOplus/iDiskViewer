package scanner

import "sort"

// FileNode is a single entry (file or directory) in the scanned tree.
// The whole tree lives in Go memory; the frontend only ever receives small
// per-level DTOs keyed by ID (see internal/tree). Keeping the tree here is the
// key decision that lets us scan millions of files without flooding the webview.
type FileNode struct {
	ID       uint64
	Name     string
	Path     string
	Size     int64 // bytes; for a directory, the aggregated size of all descendants
	IsDir    bool
	ModTime  int64 // unix seconds
	Children []*FileNode
	Parent   *FileNode
}

// finalize aggregates directory sizes bottom-up (post-order) and sorts each
// directory's children largest-first — the order the sunburst wants. It runs
// once, single-threaded, after the concurrent walk has fully completed, so it
// needs no locking. File nodes already carry their own Size.
func (n *FileNode) finalize() int64 {
	if !n.IsDir {
		return n.Size
	}
	var total int64
	for _, c := range n.Children {
		total += c.finalize()
	}
	n.Size = total
	sort.Slice(n.Children, func(i, j int) bool {
		return n.Children[i].Size > n.Children[j].Size
	})
	return total
}

// Count returns the total number of nodes in the subtree rooted at n.
func (n *FileNode) Count() int {
	count := 1
	for _, c := range n.Children {
		count += c.Count()
	}
	return count
}
