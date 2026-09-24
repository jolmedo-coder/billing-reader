// Package statement extracts transaction rows from "Estado de Cuenta" (bank
// statement) PDFs. Unlike the SMS screenshots handled by internal/patterns,
// these PDFs are generated reports (JasperReports/iText) with a real text
// layer, so no OCR is involved — just text extraction and layout-aware
// parsing.
//
// A statement's transaction table has one of a few row shapes, but every
// shape shares two traits this package relies on:
//
//  1. Each row starts with a distinguishing anchor: either "[VENCTO-dd/mm/
//     yyyy]" (mobile-banking transfer rows) or "[cod_origen:NN]" (interbank
//     transfer rows, which have no VENCTO date at all).
//  2. Somewhere within the row, the Referencia code and the Movimientos
//     amount appear together on their own text line, e.g.:
//     "MM604W2KUM987                                    $ 39.000,00"
//     possibly with extra trailing text on that same line. This holds
//     across every row shape observed, so a single regex extracts both
//     fields regardless of which anchor started the row.
package statement

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/jolmedo/billing-reader/internal/model"
)

var (
	reAnchor         = regexp.MustCompile(`\[VENCTO-(\d{2}/\d{2}/\d{4})\]|\[cod_origen:\d+\]`)
	reCodeLine       = regexp.MustCompile(`(?m)^[ \t]*([A-Z0-9]{10,20})(?:[ \t]+|$)`)
	reImporteYMoneda = regexp.MustCompile(`(?i)IMPORTE\s+Y\s+MONEDA\s+A\s+TRANSFERIR:\s*([\d.,]+)`)
	reImporteDash    = regexp.MustCompile(`(?i)Importe-([\d.,]+)`)

	reIssued    = regexp.MustCompile(`Fecha de emisi[oó]n:\s*(\d{1,2}/\d{1,2}/\d{4})`)
	reAccount   = regexp.MustCompile(`Cuenta:\s+(\d{10,})`)
	reDateRange = regexp.MustCompile(`Rango de fecha solicitado:\s*(\d{1,2}-\d{1,2}-\d{4}\s*-\s*\d{1,2}-\d{1,2}-\d{4})`)
	rePrevBal   = regexp.MustCompile(`(?i)Saldo Anterior:\s*(\$?\s*[\d.,]+)`)
	reBookBal   = regexp.MustCompile(`(?i)Saldo contable:\s*(\$?\s*[\d.,]+)`)
	reAvailBal  = regexp.MustCompile(`(?i)Saldo disponible:\s*(\$?\s*[\d.,]+)`)
	rePageCount = regexp.MustCompile(`P[aá]gina\s+\d+\s+de\s+(\d+)`)
)

// ExtractText runs `pdftotext -layout` on the given PDF and returns its full
// text, including the form-feed characters pdftotext inserts between pages
// (used later to attribute each row to a page number).
func ExtractText(pdfPath string) (string, error) {
	return runPdftotext(pdfPath, nil)
}

func extractPageRange(pdfPath string, from, to int) (string, error) {
	return runPdftotext(pdfPath, []string{"-f", strconv.Itoa(from), "-l", strconv.Itoa(to)})
}

// runPdftotext always passes -layout so table columns stay aligned.
// On Windows, Poppler often mishandles "-" (stdout), so output goes to a
// temp file instead: pdftotext -layout [opts] file.pdf tempfile.txt
func runPdftotext(pdfPath string, extra []string) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", fmt.Errorf("pdftotext not found in PATH (install poppler-utils): %w", err)
	}
	args := append([]string{"-layout"}, extra...)
	args = append(args, pdfPath)

	if runtime.GOOS == "windows" {
		tmp, err := os.CreateTemp("", "billing-reader-*.txt")
		if err != nil {
			return "", fmt.Errorf("creating pdftotext temp file: %w", err)
		}
		outPath := tmp.Name()
		_ = tmp.Close()
		defer os.Remove(outPath)

		args = append(args, outPath)
		cmd := exec.Command("pdftotext", args...)
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("pdftotext failed on %s: %w", filepath.Base(pdfPath), err)
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			return "", fmt.Errorf("reading pdftotext output for %s: %w", filepath.Base(pdfPath), err)
		}
		// Normalize line endings: Windows pdftotext outputs \r\n, but our
		// regexes expect \n. This prevents match failures on Windows.
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		return text, nil
	}

	args = append(args, "-")
	cmd := exec.Command("pdftotext", args...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("pdftotext failed on %s: %w", filepath.Base(pdfPath), err)
	}
	// Normalize line endings for consistency across platforms
	text := strings.ReplaceAll(string(out), "\r\n", "\n")
	return text, nil
}

// ExtractInfo reads only the first and last pages of an Estado de Cuenta
// PDF and returns the header/footer fields shown in the UI.
func ExtractInfo(pdfPath string) (model.StatementInfo, error) {
	first, err := extractPageRange(pdfPath, 1, 1)
	if err != nil {
		return model.StatementInfo{}, err
	}
	last := first
	if m := rePageCount.FindStringSubmatch(first); m != nil {
		n, convErr := strconv.Atoi(m[1])
		if convErr == nil && n > 1 {
			lastText, lastErr := extractPageRange(pdfPath, n, n)
			if lastErr != nil {
				return ParseInfo(first), nil
			}
			last = lastText
		}
	} else {
		text, fullErr := ExtractText(pdfPath)
		if fullErr != nil {
			return ParseInfo(first), nil
		}
		return ParseInfo(text), nil
	}
	return ParseInfo(first + "\f" + last), nil
}

// ParseText extracts every recognizable row from the full text of a
// "Estado de Cuenta" PDF (see ExtractText). Rows with no VENCTO date (the
// interbank-transfer shape) are still returned, with Date left empty —
// Referencia is the reliable identifier for cross-referencing, not the date.
func ParseText(text, sourcePDF string) []model.StatementEntry {
	anchors := reAnchor.FindAllStringSubmatchIndex(text, -1)
	if len(anchors) == 0 {
		return nil
	}

	pageOf := pageIndexer(text)

	entries := make([]model.StatementEntry, 0, len(anchors))
	for i, m := range anchors {
		start := m[0]
		end := len(text)
		if i+1 < len(anchors) {
			end = anchors[i+1][0]
		}
		window := text[start:end]

		var date string
		if m[2] != -1 && m[3] != -1 {
			date = text[m[2]:m[3]]
		}

		// Extract amount from Observaciones column first.
		// Try "IMPORTE Y MONEDA A TRANSFERIR: XXXX.XX" format (VENCTO entries)
		amountMatch := reImporteYMoneda.FindStringSubmatch(window)
		if amountMatch == nil {
			// Try "Importe-XXXX.XX" format (cod_origen entries)
			amountMatch = reImporteDash.FindStringSubmatch(window)
		}
		if amountMatch == nil {
			// No amount found in either format; skip this entry.
			continue
		}

		// Extract transaction code (Referencia) - search all potential matches
		codeMatches := reCodeLine.FindAllStringSubmatch(window, -1)
		if len(codeMatches) == 0 {
			// No recognizable Referencia code found for this anchor; skip.
			continue
		}

		// Find the first code that contains at least one digit
		// (to avoid matching pure-word strings like "TRANSFERENCIA")
		var code string
		for _, match := range codeMatches {
			candidate := match[1]
			hasDigit := false
			for _, r := range candidate {
				if r >= '0' && r <= '9' {
					hasDigit = true
					break
				}
			}
			if hasDigit {
				code = candidate
				break
			}
		}

		if code == "" {
			// No valid code found
			continue
		}

		entries = append(entries, model.StatementEntry{
			Referencia:    code,
			Date:          date,
			Amount:        amountMatch[1], // Already in correct format (e.g., "39000.00")
			Observaciones: strings.TrimSpace(window), // Store full text from Observaciones column
			SourcePDF:     sourcePDF,
			SourcePage:    pageOf(start),
		})
	}
	return entries
}

// ParseInfo extracts header fields from the first page and closing balances
// from the last page of an Estado de Cuenta text dump.
func ParseInfo(text string) model.StatementInfo {
	first, last := firstAndLastPage(text)
	info := model.StatementInfo{}
	if m := reIssued.FindStringSubmatch(first); m != nil {
		info.Issued = strings.TrimSpace(m[1])
	}
	if m := reAccount.FindStringSubmatch(first); m != nil {
		info.Account = strings.TrimSpace(m[1])
	}
	if m := reDateRange.FindStringSubmatch(first); m != nil {
		info.DateRange = strings.Join(strings.Fields(m[1]), " ")
	}
	if m := rePrevBal.FindStringSubmatch(first); m != nil {
		info.PreviousBalance = formatMoney(m[1])
	}
	if m := reBookBal.FindStringSubmatch(last); m != nil {
		info.BookBalance = formatMoney(m[1])
	}
	if m := reAvailBal.FindStringSubmatch(last); m != nil {
		info.AvailableBalance = formatMoney(m[1])
	}
	return info
}

func firstAndLastPage(text string) (first, last string) {
	pages := strings.Split(text, "\f")
	if len(pages) == 0 {
		return text, text
	}
	first = pages[0]
	last = pages[len(pages)-1]
	for i := len(pages) - 1; i >= 0; i-- {
		if strings.TrimSpace(pages[i]) != "" {
			last = pages[i]
			break
		}
	}
	return first, last
}

func formatMoney(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "$")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return "$ " + s
}

// ScanFiles extracts and parses every statement row from all given PDFs, in
// order. Header/footer info is taken from the first PDF (the app only loads
// one Estado de Cuenta at a time).
func ScanFiles(pdfPaths []string) ([]model.StatementEntry, model.StatementInfo, error) {
	var all []model.StatementEntry
	var info model.StatementInfo
	for i, path := range pdfPaths {
		text, err := ExtractText(path)
		if err != nil {
			return all, info, fmt.Errorf("extracting text from %s: %w", filepath.Base(path), err)
		}
		if i == 0 {
			info = ParseInfo(text)
		}
		all = append(all, ParseText(text, filepath.Base(path))...)
	}
	return all, info, nil
}

// normalizeAmount converts Cuban-peso-style formatting ("39.000,00", using
// "." as a thousands separator and "," as the decimal separator) into plain
// decimal notation ("39000.00"), matching the format used elsewhere in this
// app for SMS-derived amounts.
func normalizeAmount(s string) string {
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, ",", ".")
	return s
}

// pageIndexer returns a function mapping a byte offset in text to its
// 1-based page number, based on the form-feed characters pdftotext inserts
// between pages.
func pageIndexer(text string) func(offset int) int {
	var breaks []int
	for i := 0; i < len(text); i++ {
		if text[i] == '\f' {
			breaks = append(breaks, i)
		}
	}
	return func(offset int) int {
		page := 1
		for _, b := range breaks {
			if offset > b {
				page++
			} else {
				break
			}
		}
		return page
	}
}
