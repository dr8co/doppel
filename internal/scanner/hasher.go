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

// QuickHashFile computes a XXH3 hash of the first and the last portions of a file
// This is used as a quick preliminary check before computing the full hash.
func QuickHashFile(filePath string, size int64, hasher *xxh3.Hasher, buf []byte) (uint64, error) {
	if size <= 0 {
		return 0, nil
	}
	if hasher == nil {
		return 0, errors.New("hasher is nil")
	}

	//nolint:gosec
	file, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}

	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	hasher.Reset()

	n, err := file.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}

	if size < QuickHasherBufSize*2 {
		// For small files, hash the entire content
		if n > 0 {
			return xxh3.Hash(buf[:n]), nil
		}
	} else {
		// Hash first quickHashSize bytes
		if n > 0 {
			_, _ = hasher.Write(buf[:n])
		}

		// Hash last quickHashSize bytes
		n, err = file.ReadAt(buf, size-QuickHasherBufSize)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		if n > 0 {
			_, _ = hasher.Write(buf[:n])
		}
	}
	return hasher.Sum64(), nil
}
