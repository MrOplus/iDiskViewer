package tree

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"DiskViewer/internal/scanner"
)

func scanFixture(t *testing.T) *Store {
	t.Helper()
	root := t.TempDir()
	mk := func(rel string, size int) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// MB-scale sizes so du-style block rounding is negligible vs. the ratios.
	mk("big/a.bin", 5_000_000)
	mk("big/b.bin", 3_000_000)
	mk("small/c.bin", 100_000)

	res, err := scanner.New(2).Scan(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	s.Load(res.Root)
	return s
}

func TestStoreChildrenSortedWithPercent(t *testing.T) {
	s := scanFixture(t)
	root := s.Root()
	if root == nil {
		t.Fatal("nil root")
	}
	kids := s.Children(root.ID)
	if len(kids) != 2 {
		t.Fatalf("want 2 top dirs, got %d", len(kids))
	}
	// "big" (8000) must come before "small" (100), largest-first.
	if kids[0].Name != "big" {
		t.Errorf("expected 'big' first, got %q", kids[0].Name)
	}
	// big is 8000 of 8100 total ~= 98.8%.
	if kids[0].Percent < 98 || kids[0].Percent > 99 {
		t.Errorf("unexpected percent for big: %v", kids[0].Percent)
	}
}

func TestSubtreePrunesByFraction(t *testing.T) {
	s := scanFixture(t)
	root := s.Root()

	// With a 5% floor, the "small" branch (≈1.2%) must be pruned out.
	st := s.Subtree(root.ID, 6, 0.05, 1000)
	if st == nil {
		t.Fatal("nil subtree")
	}
	for _, c := range st.Children {
		if c.Name == "small" {
			t.Error("expected 'small' to be pruned at 5% threshold")
		}
	}
	if len(st.Children) != 1 {
		t.Errorf("want only 'big' to survive, got %d children", len(st.Children))
	}
}

func TestPathBreadcrumb(t *testing.T) {
	s := scanFixture(t)
	root := s.Root()
	kids := s.Children(root.ID)
	chain := s.Path(kids[0].ID)
	if len(chain) != 2 || chain[0].ID != root.ID || chain[1].ID != kids[0].ID {
		t.Errorf("breadcrumb chain wrong: %+v", chain)
	}
}
