//go:build !windows

package disk

import (
	"io/fs"
	"syscall"
)

// occupied returns the allocated size of a file, and its identity when more
// than one hard link points to it.
func occupied(info fs.FileInfo) (size int64, id fileID, linked bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), fileID{}, false
	}
	// Field widths differ between platforms, hence the conversions.
	return int64(st.Blocks) * 512, fileID{uint64(st.Dev), uint64(st.Ino)}, st.Nlink > 1
}
