// Package disk measures how much space folders occupy.
package disk

import (
	"fmt"
	"io/fs"
	"path/filepath"
)

type fileID struct{ dev, ino uint64 }

// Usage returns the bytes occupied by the files under the given folders. Files
// with several hard links count once. Git data is ignored, since cleaning
// never changes it, and so are files that cannot be read.
func Usage(dirs ...string) int64 {
	var total int64
	seen := map[fileID]bool{}
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			size, id, linked := occupied(info)
			if linked {
				if seen[id] {
					return nil
				}
				seen[id] = true
			}
			total += size
			return nil
		})
	}
	return total
}

// FormatChange renders a change in size with its sign.
func FormatChange(n int64) string {
	if n < 0 {
		return "-" + Format(-n)
	}
	return "+" + Format(n)
}

// Format renders a size in megabytes, or gigabytes from 1 GB up. Units are
// decimal: 1 MB is 1,000,000 bytes.
func Format(n int64) string {
	if n >= 1e9 {
		return fmt.Sprintf("%.2f GB", float64(n)/1e9)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/1e6)
}
