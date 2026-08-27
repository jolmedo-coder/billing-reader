// Package pdfrender rasterizes PDF pages into images so they can be fed to
// an OCR engine. It shells out to poppler-utils' pdftoppm, since the PDFs
// this app targets are made of embedded photos/screenshots with no text
// layer at all.
package pdfrender

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

// DPI controls the rendering resolution. Higher values improve OCR accuracy
// on noisy source photos at the cost of processing time.
const DPI = 300

// Page pairs a rendered page image path with its 1-based page number.
type Page struct {
	Number    int
	ImagePath string
}

// RenderPages converts every page of pdfPath into a PNG image inside a
// temporary directory and returns them in page order. The caller is
// responsible for removing the returned directory (see Page.ImagePath's
// parent) once done, e.g. via CleanupDir.
func RenderPages(pdfPath string) ([]Page, string, error) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return nil, "", fmt.Errorf("pdftoppm not found in PATH (install poppler-utils): %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "billing-reader-*")
	if err != nil {
		return nil, "", fmt.Errorf("creating temp dir: %w", err)
	}

	prefix := filepath.Join(tmpDir, "page")
	cmd := exec.Command("pdftoppm", "-png", "-r", fmt.Sprintf("%d", DPI), pdfPath, prefix)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(tmpDir)
		return nil, "", fmt.Errorf("pdftoppm failed: %w: %s", err, string(out))
	}

	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		os.RemoveAll(tmpDir)
		return nil, "", fmt.Errorf("reading rendered pages: %w", err)
	}

	pages := make([]Page, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		var num int
		name := e.Name()
		if _, err := fmt.Sscanf(name, "page-%d.png", &num); err != nil {
			continue
		}
		pages = append(pages, Page{Number: num, ImagePath: filepath.Join(tmpDir, name)})
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Number < pages[j].Number })

	if len(pages) == 0 {
		os.RemoveAll(tmpDir)
		return nil, "", fmt.Errorf("no pages were rendered from %s", pdfPath)
	}

	return pages, tmpDir, nil
}

// CleanupDir removes a temporary directory created by RenderPages.
func CleanupDir(dir string) {
	if dir != "" {
		os.RemoveAll(dir)
	}
}
