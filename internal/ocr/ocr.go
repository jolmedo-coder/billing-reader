// Package ocr extracts text from page images using Tesseract (via gosseract).
package ocr

import (
	"fmt"
	"strings"
	"sync"

	"github.com/otiai10/gosseract/v2"
)

// Languages passed to Tesseract. Spanish is required for the SMS text this
// app targets; English is kept as a fallback for stray latin characters.
const Languages = "spa+eng"

// Engine wraps a gosseract client. It is not safe for concurrent use; create
// one Engine per goroutine, or serialize calls with a mutex (done here).
type Engine struct {
	mu     sync.Mutex
	client *gosseract.Client
}

// New creates an OCR engine configured for the languages this app needs.
func New() (*Engine, error) {
	client := gosseract.NewClient()
	if err := client.SetLanguage(Languages); err != nil {
		client.Close()
		return nil, fmt.Errorf("setting tesseract language %q (is tesseract-data-spa installed?): %w", Languages, err)
	}
	return &Engine{client: client}, nil
}

// ImageToText runs OCR on the image at imagePath and returns the recognized
// text. Line endings are normalized to \n for consistent regex matching
// across platforms.
func (e *Engine) ImageToText(imagePath string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.client.SetImage(imagePath); err != nil {
		return "", fmt.Errorf("loading image %s: %w", imagePath, err)
	}
	text, err := e.client.Text()
	if err != nil {
		return "", fmt.Errorf("running OCR on %s: %w", imagePath, err)
	}
	// Normalize line endings: Tesseract on Windows may output \r\n.
	// Our regex patterns expect \n.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return text, nil
}

// Close releases the underlying Tesseract client.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.client.Close()
}
