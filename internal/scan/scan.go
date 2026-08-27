// Package scan orchestrates rendering PDF pages, running OCR on them, and
// extracting Transfer records, reporting progress along the way.
package scan

import (
	"fmt"
	"path/filepath"

	"github.com/jolmedo/billing-reader/internal/model"
	"github.com/jolmedo/billing-reader/internal/ocr"
	"github.com/jolmedo/billing-reader/internal/patterns"
	"github.com/jolmedo/billing-reader/internal/pdfrender"
)

// Progress describes the current step of a scan, for driving a UI progress
// bar/label.
type Progress struct {
	PDFPath      string
	PDFIndex     int
	PDFCount     int
	PageIndex    int
	PageCount    int
	FoundSoFar   int
	CurrentPhase string  // "rendering", "ocr", "done"
	Fraction     float64 // 0..1 across all PDFs, not just the current file
}

// ProgressFunc is called as a scan advances. It may be called from a
// background goroutine; callers updating UI state must hop back to the
// main/UI goroutine themselves (e.g. via fyne.Do).
type ProgressFunc func(Progress)

// Files runs the full pipeline (render -> OCR -> pattern match) over every
// PDF path given and returns all transfers found, in file/page order.
// SourcePDF on each row is the path as given (full path). Callers that
// cache per file should Combine after merging caches; this function does
// not drop cross-file duplicate transaction IDs.
func Files(pdfPaths []string, engine *ocr.Engine, onProgress ProgressFunc) ([]model.Transfer, error) {
	var all []model.Transfer

	for pi, pdfPath := range pdfPaths {
		report := func(pageIdx, pageCount int, phase string) {
			if onProgress != nil {
				pdfIndex := pi + 1
				onProgress(Progress{
					PDFPath:      pdfPath,
					PDFIndex:     pdfIndex,
					PDFCount:     len(pdfPaths),
					PageIndex:    pageIdx,
					PageCount:    pageCount,
					FoundSoFar:   len(all),
					CurrentPhase: phase,
					Fraction:     progressFraction(pdfIndex, len(pdfPaths), pageIdx, pageCount, phase),
				})
			}
		}

		report(0, 0, "rendering")
		pages, tmpDir, err := pdfrender.RenderPages(pdfPath)
		if err != nil {
			return all, fmt.Errorf("rendering %s: %w", filepath.Base(pdfPath), err)
		}

		for i, page := range pages {
			report(i+1, len(pages), "ocr")
			text, err := engine.ImageToText(page.ImagePath)
			if err != nil {
				pdfrender.CleanupDir(tmpDir)
				return all, fmt.Errorf("OCR on %s page %d: %w", filepath.Base(pdfPath), page.Number, err)
			}
			found := patterns.ParseText(text, pdfPath, page.Number)
			all = append(all, found...)
		}

		pdfrender.CleanupDir(tmpDir)
	}

	if onProgress != nil {
		onProgress(Progress{CurrentPhase: "done", FoundSoFar: len(all), Fraction: 1})
	}
	return all, nil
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

// progressFraction is 0..1 for the whole batch of PDFs. pdfIndex is 1-based.
// During "rendering" the current file is treated as not yet started, so a
// second file does not leave the bar stuck at 100% after the first file.
func progressFraction(pdfIndex, pdfCount, pageIndex, pageCount int, phase string) float64 {
	if phase == "done" || pdfCount <= 0 {
		return 1
	}
	completed := float64(pdfIndex - 1)
	if completed < 0 {
		completed = 0
	}
	var within float64
	if phase == "ocr" && pageCount > 0 {
		within = float64(pageIndex) / float64(pageCount)
		if within > 1 {
			within = 1
		}
	}
	f := (completed + within) / float64(pdfCount)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}
