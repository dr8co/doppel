//go:build unix

package scanner

import (
	"hash"
	"os"

	"github.com/zeebo/blake3"
	"golang.org/x/sys/unix"
)

// HashFile computes the Blake3 hash of an entire file.
func HashFile[T integral](filePath string, size T, _ hash.Hash, _ []byte) (string, error) {
	if int(size) <= QuickHasherBufSize {
		return hashSmallFile(filePath)
	}

	//nolint:gosec
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}

	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	b, err := unix.Mmap(int(file.Fd()), 0, int(size), unix.PROT_READ, unix.MAP_SHARED)
	if err != nil {
		return "", err
	}

	defer func(b []byte) {
		_ = unix.Munmap(b)
	}(b)

	h := blake3.Sum256(b)

	return string(h[:]), nil
}

func hashSmallFile(filePath string) (string, error) {
	//nolint:gosec
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	h := blake3.Sum256(data)
	return string(h[:]), nil
}
