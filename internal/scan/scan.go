// Package scan orchestrates rendering PDF pages, running OCR on them, and
// extracting Transfer records, reporting progress along the way.
// Supports concurrent processing with multiple workers.
// Can process both PDF files (which are rendered to images) and image files directly.
package scan

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jolmedo/billing-reader/internal/logger"
	"github.com/jolmedo/billing-reader/internal/model"
	"github.com/jolmedo/billing-reader/internal/ocr"
	"github.com/jolmedo/billing-reader/internal/patterns"
	"github.com/jolmedo/billing-reader/internal/pdfrender"
)

// Progress describes the current step of a scan, for driving a UI progress
// bar/label. In parallel mode, reflects aggregate progress across all workers.
type Progress struct {
	CompletedCount  int     // Number of files fully processed
	InProgressCount int     // Number of files currently being processed
	TotalCount      int     // Total number of files to process
	FoundSoFar      int     // Total transfers found so far
	CurrentPhase    string  // "processing", "done", "cancelled"
	Fraction        float64 // 0..1 progress (CompletedCount / TotalCount)
}

// ProgressFunc is called as a scan advances. It may be called from a
// background goroutine; callers updating UI state must hop back to the
// main/UI goroutine themselves (e.g. via fyne.Do).
type ProgressFunc func(Progress)

// FileTask represents a single file (PDF or image) to be processed.
type FileTask struct {
	Index    int    // Original index in the input slice (for preserving order)
	FilePath string // Full path to the file
}

// FileResult contains the result of processing a single file.
type FileResult struct {
	Index     int              // Original index (for re-ordering)
	FilePath  string           // Full path to the file
	Transfers []model.Transfer // Transfers found in this file
	Error     error            // nil if successful, error otherwise
}

// isImageFile returns true if the file extension indicates an image file.
func isImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".jpg" || ext == ".jpeg" || ext == ".png"
}

// isPDFFile returns true if the file extension indicates a PDF file.
func isPDFFile(path string) bool {
	return strings.ToLower(filepath.Ext(path)) == ".pdf"
}

// Files runs the full pipeline (render -> OCR -> pattern match) over every
// file path given, using multiple workers for parallel processing.
// Handles both PDF files (which are rendered to images first) and image files
// (which are processed directly).
// Returns all transfers found, in the original file order.
// If ctx is cancelled, processing stops early and returns partial results.
// Errors on individual files are logged; processing continues with other files.
func Files(ctx context.Context, filePaths []string, numWorkers int, onProgress ProgressFunc) ([]model.Transfer, error) {
	if len(filePaths) == 0 {
		return nil, nil
	}

	logger.Info("Starting parallel scan",
		"file_count", len(filePaths),
		"workers", numWorkers)

	// Progress tracking with atomic counters
	var (
		completedCount  atomic.Int32
		inProgressCount atomic.Int32
		foundSoFar      atomic.Int32
	)

	// Create channels
	jobs := make(chan FileTask, len(filePaths))
	results := make(chan FileResult, len(filePaths))

	// Progress reporter goroutine
	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				completed := int(completedCount.Load())
				inProgress := int(inProgressCount.Load())
				found := int(foundSoFar.Load())

				if onProgress != nil {
					onProgress(Progress{
						CompletedCount:  completed,
						InProgressCount: inProgress,
						TotalCount:      len(filePaths),
						FoundSoFar:      found,
						CurrentPhase:    "processing",
						Fraction:        float64(completed) / float64(len(filePaths)),
					})
				}

				if completed >= len(filePaths) {
					return
				}
			}
		}
	}()

	// Start worker pool
	var wg sync.WaitGroup
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			processWorker(ctx, workerID, jobs, results, &completedCount, &inProgressCount, &foundSoFar)
		}(i)
	}

	// Feed jobs to workers
	for i, path := range filePaths {
		jobs <- FileTask{Index: i, FilePath: path}
	}
	close(jobs)

	// Wait for all workers to finish and close results channel
	go func() {
		wg.Wait()
		close(results)
	}()

	// Collect results
	resultsByIndex := make(map[int]FileResult)
	var failedFiles []string

	for result := range results {
		resultsByIndex[result.Index] = result
		if result.Error != nil {
			failedFiles = append(failedFiles, filepath.Base(result.FilePath))
			logger.Error("File processing failed",
				"file", filepath.Base(result.FilePath),
				"error", result.Error)
		}
	}

	// Stop progress reporter
	<-progressDone

	// Reconstruct results in original order
	var all []model.Transfer
	for i := 0; i < len(filePaths); i++ {
		if result, ok := resultsByIndex[i]; ok && result.Error == nil {
			all = append(all, result.Transfers...)
		}
	}

	// Report final status
	phase := "done"
	if ctx.Err() == context.Canceled {
		phase = "cancelled"
		logger.Warn("Scan cancelled by user",
			"processed", len(resultsByIndex),
			"total", len(filePaths),
			"transfers_found", len(all))
	} else {
		logger.Info("Scan completed",
			"files_processed", len(resultsByIndex)-len(failedFiles),
			"files_failed", len(failedFiles),
			"transfers_found", len(all))

		if len(failedFiles) > 0 {
			logger.Warn("Some files failed to process", "failed_files", failedFiles)
		}
	}

	if onProgress != nil {
		onProgress(Progress{
			CompletedCount:  len(resultsByIndex),
			InProgressCount: 0,
			TotalCount:      len(filePaths),
			FoundSoFar:      len(all),
			CurrentPhase:    phase,
			Fraction:        1.0,
		})
	}

	return all, nil
}

// processWorker is a worker goroutine that processes files from the jobs channel.
func processWorker(ctx context.Context, workerID int, jobs <-chan FileTask, results chan<- FileResult,
	completed, inProgress, foundSoFar *atomic.Int32) {

	// Each worker creates its own OCR engine for thread safety
	engine, err := ocr.New()
	if err != nil {
		logger.Error("Worker failed to initialize OCR engine",
			"worker_id", workerID,
			"error", err)
		// Drain jobs without processing
		for range jobs {
			// Skip all jobs if OCR init failed
		}
		return
	}
	defer engine.Close()

	for task := range jobs {
		// Check for cancellation before starting
		select {
		case <-ctx.Done():
			results <- FileResult{
				Index:    task.Index,
				FilePath: task.FilePath,
				Error:    ctx.Err(),
			}
			continue
		default:
		}

		inProgress.Add(1)
		result := processSingleFile(ctx, task, engine)
		inProgress.Add(-1)
		completed.Add(1)

		if result.Error == nil {
			foundSoFar.Add(int32(len(result.Transfers)))
			logger.Info("File processed successfully",
				"worker_id", workerID,
				"file", filepath.Base(task.FilePath),
				"transfers_found", len(result.Transfers))
		}

		results <- result
	}
}

// processSingleFile processes a single file: detect type, then either render PDF
// pages and OCR them, or directly OCR an image file.
func processSingleFile(ctx context.Context, task FileTask, engine *ocr.Engine) FileResult {
	result := FileResult{
		Index:    task.Index,
		FilePath: task.FilePath,
	}

	// Determine file type and process accordingly
	if isImageFile(task.FilePath) {
		// Process image file directly
		return processImageFile(ctx, task, engine)
	} else if isPDFFile(task.FilePath) {
		// Process PDF file (render to images first)
		return processPDFFile(ctx, task, engine)
	} else {
		result.Error = fmt.Errorf("unsupported file type: %s", filepath.Ext(task.FilePath))
		return result
	}
}

// processImageFile processes a single image file directly with OCR.
func processImageFile(ctx context.Context, task FileTask, engine *ocr.Engine) FileResult {
	result := FileResult{
		Index:    task.Index,
		FilePath: task.FilePath,
	}

	// Check for cancellation
	select {
	case <-ctx.Done():
		result.Error = ctx.Err()
		return result
	default:
	}

	// Run OCR directly on the image
	text, err := engine.ImageToText(task.FilePath)
	if err != nil {
		result.Error = fmt.Errorf("OCR: %w", err)
		return result
	}

	// Parse transfers from OCR text
	found := patterns.ParseText(text, task.FilePath, 1) // page number = 1 for single images
	result.Transfers = found

	return result
}

// processPDFFile processes a single PDF file: render, OCR, pattern match.
func processPDFFile(ctx context.Context, task FileTask, engine *ocr.Engine) FileResult {
	result := FileResult{
		Index:    task.Index,
		FilePath: task.FilePath,
	}

	// Render PDF pages
	pages, tmpDir, err := pdfrender.RenderPages(task.FilePath)
	if err != nil {
		result.Error = fmt.Errorf("rendering: %w", err)
		return result
	}
	defer pdfrender.CleanupDir(tmpDir)

	// Process each page
	for _, page := range pages {
		// Check for cancellation between pages
		select {
		case <-ctx.Done():
			result.Error = ctx.Err()
			return result
		default:
		}

		text, err := engine.ImageToText(page.ImagePath)
		if err != nil {
			result.Error = fmt.Errorf("OCR on page %d: %w", page.Number, err)
			return result
		}

		found := patterns.ParseText(text, task.FilePath, page.Number)
		result.Transfers = append(result.Transfers, found...)
	}

	return result
}

// Combine concatenates cached per-file rows in orderedPaths order, then
// drops duplicate transaction IDs (first occurrence kept). Paths missing
// from byFile are skipped (not yet scanned).
func Combine(orderedPaths []string, byFile map[string][]model.Transfer) []model.Transfer {
	var all []model.Transfer
	for _, p := range orderedPaths {
		all = append(all, byFile[p]...)
	}
	return Dedupe(all)
}

// Dedupe drops repeated transfers that share the same transaction ID. This
// commonly happens when consecutive screenshots overlap (the user scrolled
// back and re-captured a message already seen on a previous page). Records
// with no recognized transaction ID are always kept, since there's no
// reliable way to tell them apart.
func Dedupe(transfers []model.Transfer) []model.Transfer {
	seen := make(map[string]bool, len(transfers))
	out := make([]model.Transfer, 0, len(transfers))
	for _, t := range transfers {
		if t.TransactionID == "" {
			out = append(out, t)
			continue
		}
		if seen[t.TransactionID] {
			continue
		}
		seen[t.TransactionID] = true
		out = append(out, t)
	}
	return out
}
