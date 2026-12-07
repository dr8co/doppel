//go:build unix

package scanner

import (
	"os"
	"syscall"
)

type fileID struct{ dev, ino uint64 }

// hardLinkKey returns the (dev, ino) identity, whether the file has more
// than one link, and whether the platform supports this at all.
func hardLinkKey(info os.FileInfo) (id fileID, linked, ok bool) {
	st, isStat := info.Sys().(*syscall.Stat_t)
	if !isStat {
		return fileID{}, false, false
	}
	// Conversions needed: field widths/signedness differ across OSes.
	//nolint:unconvert
	return fileID{dev: uint64(st.Dev), ino: uint64(st.Ino)}, st.Nlink > 1, true
}
