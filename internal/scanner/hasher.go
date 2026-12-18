package scanner

import (
	"errors"
	"io"
	"os"

	"github.com/zeebo/xxh3"
)

type integral interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

// QuickHasherBufSize is the buffer size used for quick hashing of files.
const QuickHasherBufSize = 8 * 1024 // 8 KB for quick hash

// FileInfo represents a file with its path, size, and hash.
type FileInfo struct {
	Path string `json:"path" yaml:"path"`
	Size int64  `json:"size" yaml:"size"`
	Hash string `json:"hash" yaml:"hash"`
}

// ScanOptions controls filesystem identity and traversal handling during file collection.
type ScanOptions struct {
	// MaxDepth limits the containing-directory depth when MaxDepthSet is true.
	MaxDepth        int
	MaxDepthSet     bool
	IgnoreHardlinks bool
}

// HashLeadingBytes computes the hash of the leading bytes of a file.
func HashLeadingBytes(filePath string, size int64, buf []byte) (uint64, error) {
	if size < 1 {
		return 0, nil
	}

	//nolint:gosec
	file, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}

	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	n, err := file.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	return xxh3.Hash(buf[:n]), nil
}

// HashTrailingBytes computes the hash of the trailing bytes of a file.
func HashTrailingBytes(filePath string, size int64, buf []byte) (uint64, error) {
	if size <= QuickHasherBufSize {
		return 0, nil
	}

	//nolint:gosec
	file, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}

	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	n, err := file.ReadAt(buf, size-QuickHasherBufSize)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	return xxh3.Hash(buf[:n]), nil
}
