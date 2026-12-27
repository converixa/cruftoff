package disk

import "io/fs"

// occupied returns the logical size of a file. Hard links are not detected.
func occupied(info fs.FileInfo) (size int64, id fileID, linked bool) {
	return info.Size(), fileID{}, false
}
