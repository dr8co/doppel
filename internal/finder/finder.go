// Package finder implements the core duplicate detection logic for the doppel file finder.
//
// This package provides the main algorithm for finding duplicate files using a two-stage
// hashing approach:
//  1. Quick hash: Fast partial XXH3 hashing to eliminate most non-duplicates
//  2. Full hash: Complete Blake3 hashing for final duplicate confirmation
//
// The package processes files in parallel using configurable worker goroutines and
// maintains statistics about the duplicate detection process.
package finder

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/briandowns/spinner"
	"github.com/zeebo/blake3"

	"github.com/dr8co/doppel/internal/logger"
	"github.com/dr8co/doppel/internal/model"
	"github.com/dr8co/doppel/internal/scanner"
)

const (
	chunkSize = 64 * 1024 // 64 KB for hashing
)

// fileInfoQuickHash is a helper struct for quick hashing.
type fileInfoQuickHash struct {
	path string
	size int64
	hash uint64
}

// FindDuplicatesByHash processes files with same sizes and returns a [model.DuplicateReport] directly.
func FindDuplicatesByHash(ctx context.Context, sizeGroups map[int64][]scanner.FileInfo,
	numWorkers int, stats *model.Stats, verbose bool) (*model.DuplicateReport, error,
) {
	return FindDuplicatesByHashWithOutput(ctx, sizeGroups, numWorkers, stats, verbose, os.Stderr)
}

// FindDuplicatesByHashWithOutput processes files and writes progress diagnostics to progressOut.
func FindDuplicatesByHashWithOutput(ctx context.Context, sizeGroups map[int64][]scanner.FileInfo,
	numWorkers int, stats *model.Stats, verbose bool, progressOut io.Writer) (*model.DuplicateReport, error,
) {
	candidateFiles := make([]scanner.FileInfo, 0, len(sizeGroups))
	for _, files := range sizeGroups {
		if len(files) > 1 {
			candidateFiles = append(candidateFiles, files...)
		}
	}

	if len(candidateFiles) < 2 {
		return &model.DuplicateReport{ScanDate: time.Now(), Stats: stats, Groups: nil}, nil
	}

	candidateFiles = slices.Clip(candidateFiles)

	if verbose {
		_, _ = fmt.Fprintf(progressOut, "\n🔐 Multi-stage hashing %d candidate files with %d workers.\n\n", len(candidateFiles), numWorkers)
	}

	sp := spinner.New(spinner.CharSets[7], 100*time.Millisecond, spinner.WithSuffix(" processing..."), spinner.WithWriter(progressOut))
	_ = sp.Color("fgHiBlue", "bold")
	sp.Start()

	// Stage 1: Hashing the leading bytes
	var now time.Time
	if verbose {
		_, _ = fmt.Fprintln(progressOut, "Stage 1: Hashing the leading bytes...")
		now = time.Now()
	}

	leadingGroups := hashLeading(ctx, candidateFiles, numWorkers, stats)
	sp.Stop()

	if verbose {
		elapsed := time.Since(now).Round(time.Millisecond).String()
		_, _ = fmt.Fprintf(progressOut, "Hashing the leading bytes took %s.\n\n", elapsed)
	}

	// Eliminate
	trailingCandidates := make([]fileInfoQuickHash, 0, len(candidateFiles))
	for _, files := range leadingGroups {
		if len(files) > 1 {
			trailingCandidates = append(trailingCandidates, files...)
		}
	}

	// If no candidates for the next stage, return early
	if len(trailingCandidates) < 2 {
		return &model.DuplicateReport{ScanDate: time.Now(), Stats: stats, Groups: nil}, nil
	}

	trailingCandidates = slices.Clip(trailingCandidates)

	sp2 := spinner.New(spinner.CharSets[57], 100*time.Millisecond, spinner.WithSuffix(" hang on..."), spinner.WithWriter(progressOut))
	_ = sp2.Color("fgHiBlue", "bold")
	sp2.Start()

	// Stage 2: Hashing the trailing bytes
	if verbose {
		_, _ = fmt.Fprintf(progressOut, "Stage 2: Hashing the trailing bytes of %d files...\n", len(trailingCandidates))
		now = time.Now()
	}

	trailingGroups := hashTrailing(ctx, trailingCandidates, numWorkers, stats)
	sp2.Stop()

	if verbose {
		elapsed := time.Since(now).Round(time.Millisecond).String()
		_, _ = fmt.Fprintf(progressOut, "Hashing the trailing bytes took %s.\n\n", elapsed)
	}

	// Eliminate
	fullHashCandidates := make([]fileInfoQuickHash, 0, len(trailingCandidates))
	for _, files := range trailingGroups {
		if len(files) > 1 {
			fullHashCandidates = append(fullHashCandidates, files...)
		}
	}

	// If no candidates for the next stage, return early
	if len(fullHashCandidates) < 2 {
		return &model.DuplicateReport{ScanDate: time.Now(), Stats: stats, Groups: nil}, nil
	}

	fullHashCandidates = slices.Clip(fullHashCandidates)

	sp3 := spinner.New(spinner.CharSets[69], 100*time.Millisecond, spinner.WithSuffix(" almost there..."), spinner.WithWriter(progressOut))
	_ = sp3.Color("fgHiBlue", "bold")
	sp3.Start()

	// Stage 3: Hashing the full file
	if verbose {
		_, _ = fmt.Fprintf(progressOut, "Stage 3: Full hashing %d files with potential duplicates...\n", len(fullHashCandidates))
		now = time.Now()
	}

	hashGroups := fullHash(ctx, fullHashCandidates, numWorkers, stats)
	sp3.Stop()

	if verbose {
		elapsed := time.Since(now).Round(time.Millisecond).String()
		_, _ = fmt.Fprintf(progressOut, "Full hashing took %s.\n", elapsed)
	}

	groups := make([]model.DuplicateGroup, 0, len(hashGroups))
	totalWasted := uint64(0)
	groupID := 0

	for _, files := range hashGroups {
		if len(files) > 1 {
			groupID++
			filePaths := make([]string, len(files))

			for i, fi := range files {
				filePaths[i] = fi.Path
			}

			size := files[0].Size
			//nolint:gosec
			wasted := uint64(size) * uint64(len(files)-1)
			totalWasted += wasted

			groups = append(groups, model.DuplicateGroup{
				ID:          groupID,
				Count:       len(files),
				Size:        size,
				WastedSpace: wasted,
				Files:       filePaths,
			})

			stats.IncrementDuplicateGroups()
			stats.AddDuplicateFiles(uint64(len(files)))
		}
	}

	return &model.DuplicateReport{ScanDate: time.Now(), Stats: stats, TotalWastedSpace: totalWasted, Groups: slices.Clip(groups)}, nil
}

func hashLeading(ctx context.Context, candidateFiles []scanner.FileInfo, numWorkers int, stats *model.Stats) map[uint64][]fileInfoQuickHash {
	if len(candidateFiles) < 2 {
		return map[uint64][]fileInfoQuickHash{}
	}

	if numWorkers > len(candidateFiles) {
		numWorkers = len(candidateFiles)
	}

	quickWorkChan := make(chan scanner.FileInfo, len(candidateFiles))
	quickResultChan := make(chan fileInfoQuickHash, len(candidateFiles))

	// Start workers for quick hashing
	var quickWg sync.WaitGroup
	for range numWorkers {
		quickWg.Go(func() {
			buf := make([]byte, scanner.QuickHasherBufSize)
			for item := range quickWorkChan {
				hash, err := scanner.HashLeadingBytes(item.Path, item.Size, buf)
				if err != nil {
					logError(ctx, err, "leading", item.Path)
					stats.IncrementErrorCount()
					continue
				}
				select {
				case quickResultChan <- fileInfoQuickHash{path: item.Path, size: item.Size, hash: hash}:
				case <-ctx.Done():
					return
				}
			}
		})
	}

	// Send work for quick hashing
	go func() {
		defer close(quickWorkChan)
		for _, file := range candidateFiles {
			select {
			case quickWorkChan <- file:
			case <-ctx.Done():
				return
			}
		}
	}()

	// Wait for quick hashing workers to finish
	go func() {
		quickWg.Wait()
		close(quickResultChan)
	}()

	// Collect quick hash results and group by quick hash
	quickHashGroups := make(map[uint64][]fileInfoQuickHash, len(candidateFiles))
	for result := range quickResultChan {
		quickHashGroups[result.hash] = append(quickHashGroups[result.hash], result)
		stats.IncrementProcessedFiles()
	}

	return quickHashGroups
}

func hashTrailing(ctx context.Context, candidateFiles []fileInfoQuickHash, numWorkers int, stats *model.Stats) map[uint64][]fileInfoQuickHash {
	if len(candidateFiles) < 2 {
		return map[uint64][]fileInfoQuickHash{}
	}

	if numWorkers > len(candidateFiles) {
		numWorkers = len(candidateFiles)
	}

	quickWorkChan := make(chan fileInfoQuickHash, len(candidateFiles))
	quickResultChan := make(chan fileInfoQuickHash, len(candidateFiles))

	// Start workers for quick hashing
	var quickWg sync.WaitGroup
	for range numWorkers {
		quickWg.Go(func() {
			buf := make([]byte, scanner.QuickHasherBufSize)
			for item := range quickWorkChan {
				hash, err := scanner.HashTrailingBytes(item.path, item.size, buf)
				if err != nil {
					logError(ctx, err, "trailing", item.path)
					stats.IncrementErrorCount()
					continue
				}
				select {
				case quickResultChan <- fileInfoQuickHash{path: item.path, size: item.size, hash: hash}:
				case <-ctx.Done():
					return
				}
			}
		})
	}

	// Send work for quick hashing
	go func() {
		defer close(quickWorkChan)
		for _, file := range candidateFiles {
			select {
			case quickWorkChan <- file:
			case <-ctx.Done():
				return
			}
		}
	}()

	// Wait for quick hashing workers to finish
	go func() {
		quickWg.Wait()
		close(quickResultChan)
	}()

	// Collect quick hash results and group by quick hash
	quickHashGroups := make(map[uint64][]fileInfoQuickHash, len(candidateFiles))
	for result := range quickResultChan {
		quickHashGroups[result.hash] = append(quickHashGroups[result.hash], result)
	}

	return quickHashGroups
}

// fullHash performs full hashing for candidates, groups by hash.
func fullHash(ctx context.Context, fullHashCandidates []fileInfoQuickHash, numWorkers int, stats *model.Stats) map[string][]scanner.FileInfo {
	if numWorkers > len(fullHashCandidates) {
		numWorkers = len(fullHashCandidates)
	}

	// Create channels for full hashing
	fullWorkChan := make(chan fileInfoQuickHash, len(fullHashCandidates))
	fullResultChan := make(chan scanner.FileInfo, len(fullHashCandidates))

	// Start workers for full hashing
	var fullWg sync.WaitGroup
	for range numWorkers {
		fullWg.Go(func() {
			hasher := blake3.New()
			buf := make([]byte, chunkSize)
			for item := range fullWorkChan {
				hash, err := scanner.HashFile(item.path, item.size, hasher, buf)
				if err != nil {
					logError(ctx, err, "full", item.path)
					stats.IncrementErrorCount()
					continue
				}

				select {
				case fullResultChan <- scanner.FileInfo{Path: item.path, Size: item.size, Hash: hash}:
				case <-ctx.Done():
					return
				}
			}
		})
	}

	// Send work for full hashing
	go func() {
		defer close(fullWorkChan)
		for _, file := range fullHashCandidates {
			select {
			case fullWorkChan <- file:
			case <-ctx.Done():
				return
			}
		}
	}()

	// Wait for full hashing workers to finish
	go func() {
		fullWg.Wait()
		close(fullResultChan)
	}()

	// Collect results and group by full hash
	hashGroups := make(map[string][]scanner.FileInfo)
	for result := range fullResultChan {
		hashGroups[result.Hash] = append(hashGroups[result.Hash], result)
	}

	return hashGroups
}

// logError logs errors encountered during file processing.
func logError(ctx context.Context, err error, action, filePath string) {
	if errors.Is(err, os.ErrNotExist) {
		logger.ErrorAttrs(ctx, "file (likely) removed after the scan but before hashing", slog.String("path", filePath), slog.String("err", err.Error()))
		return
	}

	if filepathErr, ok := errors.AsType[*os.PathError](err); ok {
		logger.ErrorAttrs(ctx, "failed to hash the "+action+" bytes a file", slog.String("path", filepathErr.Path), slog.String("op", filepathErr.Op), slog.String("err", filepathErr.Err.Error()))
	} else {
		logger.ErrorAttrs(ctx, "failed to hash the "+action+" bytes a file", slog.String("path", filePath), slog.String("err", err.Error()))
	}
}
