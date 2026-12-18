//go:build !unix

package scanner

import (
	"errors"
	"hash"
	"io"
	"os"
)

// HashFile computes the hash of an entire file.
func HashFile[T integral](filePath string, _ T, hasher hash.Hash, buf []byte) (string, error) {
	if hasher == nil {
		return "", errors.New("hasher is nil")
	}
	//nolint:gosec
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}

	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	hasher.Reset()
	if _, err = io.CopyBuffer(hasher, file, buf); err != nil {
		return "", err
	}

	return string(hasher.Sum(nil)), nil
}
