package disk

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFormat(t *testing.T) {
	for n, want := range map[int64]string{0: "0.00 MB", 1_500_000: "1.50 MB", 2_250_000_000: "2.25 GB"} {
		if got := Format(n); got != want {
			t.Errorf("%d: got %s, want %s", n, got, want)
		}
	}
}

func TestFormatChange(t *testing.T) {
	for n, want := range map[int64]string{0: "+0.00 MB", 1_500_000: "+1.50 MB", -2_250_000_000: "-2.25 GB"} {
		if got := FormatChange(n); got != want {
			t.Errorf("%d: got %s, want %s", n, got, want)
		}
	}
}

func TestFree(t *testing.T) {
	if n, err := Free(t.TempDir()); err != nil || n <= 0 {
		t.Errorf("got %d, %v", n, err)
	}
	if _, err := Free(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing folder should give an error")
	}
}

func TestUsage(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a")
	if err := os.WriteFile(file, make([]byte, 100_000), 0o644); err != nil {
		t.Fatal(err)
	}
	one := Usage(dir)
	if one < 100_000 {
		t.Errorf("got %d", one)
	}
	if runtime.GOOS != "windows" {
		if err := os.Link(file, filepath.Join(dir, "b")); err != nil {
			t.Skip(err)
		}
		if two := Usage(dir); two != one {
			t.Errorf("hard link counted twice: %d, then %d", one, two)
		}
	}
	if Usage(filepath.Join(dir, "missing")) != 0 {
		t.Error("a missing folder should use no space")
	}
}
