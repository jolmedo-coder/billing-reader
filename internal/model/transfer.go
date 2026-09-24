// Package model defines the data types shared across the billing-reader app.
package model

import (
	"path/filepath"
	"strconv"
)

// Kind identifies which SMS pattern a Transfer was parsed from.
type Kind string

const (
	KindSent     Kind = "sent"     // Pattern A: outgoing transfer confirmation
	KindReceived Kind = "received" // Pattern B: incoming transfer notification
)

// Transfer holds the fields extracted from a single bank-transfer SMS found
// inside a screenshot/photo embedded in a PDF page.
type Transfer struct {
	SourcePDF     string // full path; the table/export Source PDF column shows the basename
	SourcePage    int
	Kind          Kind
	Date          string
	Phone         string // sender phone (Pattern B only, may be empty)
	Account       string // Beneficiario / cuenta
	Ordenante     string // Pattern A only, may be empty
	Amount        string
	Currency      string
	TransactionID string
	RemainingBal  string // Saldo restante (Pattern A only, may be empty)
	StatementPage int    // page in Estado de Cuenta when matched; 0 if unmatched
}

// Headers returns the column titles used for table display and export,
// in the same order as Values.
func Headers() []string {
	return []string{
		"Date", "Phone", "Account", "Amount", "Transaction ID",
		"Source PDF", "PageTr", "PageEC",
	}
}

// ColumnSourcePDF is the 0-based index of the Source PDF column in Headers.
const ColumnSourcePDF = 5

// ColumnWidths returns a UI table width for each Headers() column.
// Optimized for typical data: dates, phone numbers, account numbers, amounts, transaction IDs, and filenames
func ColumnWidths() []float32 {
	return []float32{
		85,  // Date: "10/08/2026" (10 chars)
		110, // Phone: phone numbers or empty
		175, // Account: "0525045000146818" (16-20 digits)
		105, // Amount: "4.137.763,62" or "39000.00" (10-12 chars)
		165, // Transaction ID: "MM604WJGJFV987" (14-20 chars)
		220, // Source PDF: filename (can be long)
		60,  // PageTr: page numbers like "17"
		60,  // PageEC: page numbers like "18"
	}
}

// Values returns the row values corresponding to Headers, in order.
func (t Transfer) Values() []string {
	pageEC := ""
	if t.StatementPage > 0 {
		pageEC = strconv.Itoa(t.StatementPage)
	}
	return []string{
		t.Date,
		t.Phone,
		t.Account,
		t.Amount,
		t.TransactionID,
		filepath.Base(t.SourcePDF),
		strconv.Itoa(t.SourcePage),
		pageEC,
	}
}
