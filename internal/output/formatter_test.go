package output

import (
	"testing"

	"github.com/dr8co/doppel/internal/model"
)

// TestFormatBytes tests the FormatBytes function to ensure it correctly converts byte counts into human-readable formats.
func TestFormatBytes(t *testing.T) {
	tests := []struct {
		name     string
		bytes    int64
		expected string
	}{
		{
			name:     "zero bytes",
			bytes:    0,
			expected: "0 B",
		},
		{
			name:     "bytes",
			bytes:    500,
			expected: "500 B",
		},
		{
			name:     "kilobytes",
			bytes:    1500,
			expected: "1.5 KB",
		},
		{
			name:     "megabytes",
			bytes:    1500000,
			expected: "1.5 MB",
		},
		{
			name:     "gigabytes",
			bytes:    1500000000,
			expected: "1.5 GB",
		},
		{
			name:     "terabytes",
			bytes:    1500000000000,
			expected: "1.5 TB",
		},
		{
			name:     "petabytes",
			bytes:    1500000000000000,
			expected: "1.5 PB",
		},
		{
			name:     "exabytes",
			bytes:    1500000000000000000,
			expected: "1.5 EB",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FormatBytes(tt.bytes)
			if result != tt.expected {
				t.Errorf("FormatBytes(%d) = %s, want %s", tt.bytes, result, tt.expected)
			}
		})
	}
}

func TestSortReportDeterministicOrder(t *testing.T) {
	report := &model.DuplicateReport{
		Groups: []model.DuplicateGroup{
			{ID: 2, Size: 200, WastedSpace: 50, Count: 2, Files: []string{"/tmp/z.txt", "/tmp/a.txt"}},
			{ID: 1, Size: 100, WastedSpace: 10, Count: 3, Files: []string{"/tmp/m.txt", "/tmp/b.txt"}},
		},
	}

	SortReport(report, "path", false)
	if report.Groups[0].ID != 1 || report.Groups[1].ID != 2 {
		t.Fatalf("path sort mismatch: got group IDs %d,%d want 1,2", report.Groups[0].ID, report.Groups[1].ID)
	}
	if report.Groups[0].Files[0] != "/tmp/a.txt" || report.Groups[0].Files[1] != "/tmp/z.txt" {
		t.Fatalf("path sort in group: got %v want [/tmp/a.txt /tmp/z.txt]", report.Groups[0].Files)
	}

	SortReport(report, "size", true)
	if report.Groups[0].ID != 1 || report.Groups[1].ID != 2 {
		t.Fatalf("size reverse sort mismatch: got group IDs %d,%d want 1,2", report.Groups[0].ID, report.Groups[1].ID)
	}
	if err := SortReport(report, "bogus", false); err == nil {
		t.Fatal("SortReport() error = nil, want invalid sort error")
	}
}
