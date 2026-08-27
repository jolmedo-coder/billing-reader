// Command billing-reader is a desktop app that scans PDF files containing
// photos/screenshots of bank-transfer SMS messages, extracts the transfer
// details via OCR + pattern matching, and lets the user export them.
package main

import "github.com/jolmedo/billing-reader/internal/ui"

func main() {
	ui.Run()
}
