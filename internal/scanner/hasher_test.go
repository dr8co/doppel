package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/zeebo/blake3"
	"github.com/zeebo/xxh3"
)

const chunkSize = 64 * 1024 // 64 KB

// HashFile computes Blake3 hash of the entire file.
func hashFile(filePath string, size int64) (string, error) {
	hasher := blake3.New()
	buf := make([]byte, chunkSize)

	return HashFile(filePath, size, hasher, buf)

}

// TestHashFile tests the [HashFile] function for various scenarios, including typical file content and edge cases.
func TestHashFile(t *testing.T) {
	// Create a temporary directory for test files
	tempDir, err := os.MkdirTemp("", "hasher_test")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer func(path string) {
		err := os.RemoveAll(path)
		if err != nil {
			t.Errorf("Failed to remove temp directory: %v", err)
		}
	}(tempDir)

	tests := []struct {
		name    string
		content string
		wantErr bool
	}{
		{
			name:    "empty file",
			content: "",
			wantErr: false,
		},
		{
			name:    "small file",
			content: "Hello, world!",
			wantErr: false,
		},
		{
			name:    "larger file",
			content: string(make([]byte, 1024)), // 1KB of zero bytes
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create a test file with the specified content
			filePath := filepath.Join(tempDir, tt.name)
			err := os.WriteFile(filePath, []byte(tt.content), 0644)
			if err != nil {
				t.Fatalf("Failed to create test file: %v", err)
			}

			// Compute the expected hash
			hasher := blake3.New()
			_, err = hasher.Write([]byte(tt.content))
			if err != nil {
				t.Fatalf("Failed to compute expected hash: %v", err)
			}
			expectedHash := fmt.Sprintf("%x", hasher.Sum(nil))

			// Call the function being tested
			gotHash, err := hashFile(filePath, int64(len(tt.content)))

			// Check for errors
			if (err != nil) != tt.wantErr {
				t.Errorf("HashFile() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			// If we expect an error, don't check the hash
			if tt.wantErr {
				return
			}

			// Verify the hash matches what we expect
			if bytesToHex(gotHash) != expectedHash {
				t.Errorf("HashFile() = %v, want %v", gotHash, expectedHash)
			}
		})
	}

	// Test with a non-existent file
	t.Run("non-existent file", func(t *testing.T) {
		_, err := hashFile(filepath.Join(tempDir, "non-existent-file"), 1)
		if err == nil {
			t.Errorf("HashFile() expected error for non-existent file, got nil")
		}
	})
}

// TestFileInfo tests the behavior and values of the [FileInfo] struct, ensuring correctness of its fields.
func TestFileInfo(t *testing.T) {
	// Test the FileInfo struct
	fileInfo := FileInfo{
		Path: "/path/to/file",
		Size: 1024,
		Hash: "abcdef1234567890",
	}

	if fileInfo.Path != "/path/to/file" {
		t.Errorf("FileInfo.Path = %v, want %v", fileInfo.Path, "/path/to/file")
	}

	if fileInfo.Size != 1024 {
		t.Errorf("FileInfo.Size = %v, want %v", fileInfo.Size, 1024)
	}

	if fileInfo.Hash != "abcdef1234567890" {
		t.Errorf("FileInfo.Hash = %v, want %v", fileInfo.Hash, "abcdef1234567890")
	}
}

// bytesToHex converts a string of bytes into its hexadecimal string representation.
func bytesToHex(b string) string {
	return fmt.Sprintf("%x", b)
}

func TestHashLeadingBytes(t *testing.T) {
	tempDir := t.TempDir()
	smallContent := []byte("leading bytes are hashed")
	smallFilePath := filepath.Join(tempDir, "small.txt")
	if err := os.WriteFile(smallFilePath, smallContent, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	largeContent := make([]byte, QuickHasherBufSize*3)
	for i := range largeContent {
		largeContent[i] = byte(i % 256)
	}
	largeFilePath := filepath.Join(tempDir, "large.txt")
	if err := os.WriteFile(largeFilePath, largeContent, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	tests := []struct {
		name    string
		file    string
		size    int64
		want    uint64
		wantErr bool
	}{
		{
			name: "hashes short file content",
			file: smallFilePath,
			size: int64(len(smallContent)),
			want: xxh3.Hash(smallContent),
		},
		{
			name: "hashes leading bytes",
			file: largeFilePath,
			size: int64(len(largeContent)),
			want: xxh3.Hash(largeContent[:QuickHasherBufSize]),
		},
		{
			name: "zero size",
			file: filepath.Join(tempDir, "non-existent-file"),
			size: 0,
		},
		{
			name:    "non-existent file",
			file:    filepath.Join(tempDir, "missing-file"),
			size:    1,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := HashLeadingBytes(tt.file, tt.size, make([]byte, QuickHasherBufSize))
			if (err != nil) != tt.wantErr {
				t.Fatalf("HashLeadingBytes() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("HashLeadingBytes() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHashTrailingBytes(t *testing.T) {
	tempDir := t.TempDir()
	content := make([]byte, QuickHasherBufSize*3)
	for i := range content {
		content[i] = byte(i % 256)
	}
	filePath := filepath.Join(tempDir, "trailing.txt")
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	tests := []struct {
		name    string
		file    string
		size    int64
		want    uint64
		wantErr bool
	}{
		{
			name: "hashes trailing bytes",
			file: filePath,
			size: int64(len(content)),
			want: xxh3.Hash(content[len(content)-QuickHasherBufSize:]),
		},
		{
			name: "file at buffer size",
			file: filePath,
			size: QuickHasherBufSize,
		},
		{
			name: "file smaller than buffer size",
			file: filePath,
			size: QuickHasherBufSize - 1,
		},
		{
			name:    "non-existent file larger than buffer size",
			file:    filepath.Join(tempDir, "missing-file"),
			size:    QuickHasherBufSize + 1,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := HashTrailingBytes(tt.file, tt.size, make([]byte, QuickHasherBufSize))
			if (err != nil) != tt.wantErr {
				t.Fatalf("HashTrailingBytes() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("HashTrailingBytes() = %v, want %v", got, tt.want)
			}
		})
	}
}
