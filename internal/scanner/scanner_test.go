package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// onDisk returns the allocated size of a file the same way the scanner does, so
// expectations track du-style block accounting rather than logical bytes.
func onDisk(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return diskSize(info)
}

// buildFixture creates a known directory tree and returns its root.
func buildFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	write := func(rel string, size int) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("a.bin", 100)
	write("sub/b.bin", 200)
	write("sub/c.bin", 50)
	write("sub/deep/d.bin", 1000)
	write("empty/.keep", 0)

	return root
}

func TestScanAggregatesSizes(t *testing.T) {
	root := buildFixture(t)
	want := onDisk(t, filepath.Join(root, "a.bin")) +
		onDisk(t, filepath.Join(root, "sub/b.bin")) +
		onDisk(t, filepath.Join(root, "sub/c.bin")) +
		onDisk(t, filepath.Join(root, "sub/deep/d.bin")) +
		onDisk(t, filepath.Join(root, "empty/.keep"))

	res, err := New(4).Scan(context.Background(), root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if res.Root.Size != want {
		t.Errorf("root size = %d, want %d", res.Root.Size, want)
	}
	if res.Bytes != want {
		t.Errorf("progress bytes = %d, want %d", res.Bytes, want)
	}
	if res.Files != 5 {
		t.Errorf("files = %d, want 5 (incl. .keep)", res.Files)
	}

	// Children must be sorted largest-first.
	for i := 1; i < len(res.Root.Children); i++ {
		if res.Root.Children[i-1].Size < res.Root.Children[i].Size {
			t.Errorf("children not sorted desc: %v", res.Root.Children)
		}
	}

	// "sub" should aggregate its three descendant files (b, c, d).
	wantSub := onDisk(t, filepath.Join(root, "sub/b.bin")) +
		onDisk(t, filepath.Join(root, "sub/c.bin")) +
		onDisk(t, filepath.Join(root, "sub/deep/d.bin"))
	var sub *FileNode
	for _, c := range res.Root.Children {
		if c.Name == "sub" {
			sub = c
		}
	}
	if sub == nil {
		t.Fatal("sub dir missing")
	}
	if sub.Size != wantSub {
		t.Errorf("sub size = %d, want %d", sub.Size, wantSub)
	}
}

func TestScanCancellation(t *testing.T) {
	root := buildFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before starting

	res, err := New(4).Scan(ctx, root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if !res.Cancelled {
		t.Error("expected Cancelled = true")
	}
}

func TestScanSingleFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "lonely.bin")
	if err := os.WriteFile(p, make([]byte, 42), 0o644); err != nil {
		t.Fatal(err)
	}
	want := onDisk(t, p)
	res, err := New(0).Scan(context.Background(), p)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if res.Root.Size != want || res.Root.IsDir {
		t.Errorf("single file: size=%d want=%d isDir=%v", res.Root.Size, want, res.Root.IsDir)
	}
}
