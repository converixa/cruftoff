//go:build !windows

package disk

import "syscall"

// Free returns the space available to the user on the disk holding path.
func Free(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	// Field types differ between platforms, hence the conversions.
	return int64(st.Bavail) * int64(st.Bsize), nil
}
