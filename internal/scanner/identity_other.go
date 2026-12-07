//go:build !unix

package scanner

import "os"

type fileID struct{}

func hardLinkKey(os.FileInfo) (fileID, bool, bool) { return fileID{}, false, false }

