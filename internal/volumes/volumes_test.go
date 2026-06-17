package volumes

import (
	"runtime"
	"testing"
)

// TestListReturnsStartupDisk verifies enumeration works against the live system
// and surfaces the root ("/") volume first with a non-zero capacity.
func TestListReturnsStartupDisk(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("filesystem-shape assumptions are unix-only; got %s", runtime.GOOS)
	}
	vols, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(vols) == 0 {
		t.Fatal("expected at least one volume")
	}
	root := vols[0]
	if !root.IsRoot {
		t.Errorf("expected first volume to be the startup disk, got %q", root.Mountpoint)
	}
	if root.Total == 0 {
		t.Error("root volume reported zero total capacity")
	}
	if root.UsedPercent < 0 || root.UsedPercent > 100 {
		t.Errorf("usedPercent out of range: %v", root.UsedPercent)
	}
}
