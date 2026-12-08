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

func TestRemoveUpdatesAncestors(t *testing.T) {
	s := scanFixture(t)
	root := s.Root()
	kids := s.Children(root.ID)
	big := kids[0]
	bigKids := s.Children(big.ID)
	a := bigKids[0] // a.bin, the largest file

	b, f, ok := s.Remove(a.ID)
	if !ok || b != a.Size || f != 1 {
		t.Fatalf("Remove = (%d, %d, %v), want (%d, 1, true)", b, f, ok, a.Size)
	}
	if got := s.Root().Size; got != root.Size-a.Size {
		t.Errorf("root size = %d, want %d", got, root.Size-a.Size)
	}
	if _, ok := s.PathOf(a.ID); ok {
		t.Error("removed node still indexed")
	}
	if n := len(s.Children(big.ID)); n != 1 {
		t.Errorf("big has %d children, want 1", n)
	}
	// Removing a whole directory drops its descendants from the index too.
	if _, _, ok := s.Remove(big.ID); !ok {
		t.Fatal("remove big failed")
	}
	if _, ok := s.PathOf(bigKids[1].ID); ok {
		t.Error("descendant of removed dir still indexed")
	}
	if _, _, ok := s.Remove(root.ID); ok {
		t.Error("removing root should fail")
	}
}

func TestReplaceGraftsRescan(t *testing.T) {
	s := scanFixture(t)
	root := s.Root()
	small := s.Children(root.ID)[1]
	smallPath, base, gen, ok := s.RescanBase(small.ID)
	if !ok {
		t.Fatal("RescanBase failed")
	}

	// Grow "small" on disk, then rescan just that folder.
	if err := os.WriteFile(filepath.Join(smallPath, "d.bin"), make([]byte, 10_000_000), 0o644); err != nil {
		t.Fatal(err)
	}
	sc := scanner.New(2)
	sc.SetIDBase(base)
	res, err := sc.Scan(context.Background(), smallPath)
	if err != nil {
		t.Fatal(err)
	}
	db, df, ok := s.Replace(small.ID, gen, res.Root)
	if !ok || df != 1 || db < 9_900_000 {
		t.Fatalf("Replace = (%d, %d, %v)", db, df, ok)
	}

	// Same ID, same name, bigger; root grew by the same delta; re-sorted.
	kids := s.Children(root.ID)
	if kids[0].ID != small.ID || kids[0].Name != "small" {
		t.Errorf("expected rescanned 'small' (now ~10MB) to be listed first, got %+v", kids[0])
	}
	if got := s.Root().Size; got != root.Size+db {
		t.Errorf("root size = %d, want %d", got, root.Size+db)
	}
	if n := len(s.Children(small.ID)); n != 2 {
		t.Errorf("small has %d children, want 2", n)
	}
	// New IDs must not collide with existing ones.
	seen := map[uint64]bool{}
	var walk func(id uint64)
	walk = func(id uint64) {
		if seen[id] {
			t.Fatalf("duplicate id %d", id)
		}
		seen[id] = true
		for _, c := range s.Children(id) {
			walk(c.ID)
		}
	}
	walk(root.ID)

	// A stale generation (tree reloaded meanwhile) must be rejected.
	if _, _, ok := s.Replace(small.ID, gen-1, res.Root); ok {
		t.Error("stale gen accepted")
	}
}
