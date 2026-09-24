package model

import "strconv"

// StatementInfo holds header/footer fields from an Estado de Cuenta PDF
// (first page and last page).
type StatementInfo struct {
	Issued           string // Fecha de emisión
	Account          string // Cuenta
	DateRange        string // Rango de fecha solicitado
	PreviousBalance  string // Saldo anterior
	BookBalance      string // Saldo contable
	AvailableBalance string // Saldo disponible
}

// Empty reports whether no header/footer fields were recovered.
func (i StatementInfo) Empty() bool {
	return i.Issued == "" && i.Account == "" && i.DateRange == "" &&
		i.PreviousBalance == "" && i.BookBalance == "" && i.AvailableBalance == ""
}

// Display returns a short multi-line summary for the UI, formatted vertically.
func (i StatementInfo) Display() string {
	if i.Empty() {
		return "No \"Estado de Cuenta\" loaded."
	}
	return "Fecha de emisión: " + dash(i.Issued) +
		"\nCuenta: " + dash(i.Account) +
		"\nRango de fechas: " + dash(i.DateRange) +
		"\nSaldo anterior: " + dash(i.PreviousBalance) +
		"\nSaldo contable: " + dash(i.BookBalance) +
		"\nSaldo disponible: " + dash(i.AvailableBalance)
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// StatementEntry holds one row extracted from a "Estado de Cuenta" (bank
// statement) PDF: a transaction reference code, its VENCTO date (when
// present — some row shapes don't include one), and the amount shown in
// the Movimientos column.
type StatementEntry struct {
	Referencia    string
	Date          string // VENCTO date, dd/mm/yyyy; may be empty
	Amount        string
	Observaciones string // Full text from Observaciones column (between anchors)
	SourcePDF     string
	SourcePage    int
}

// StatementHeaders returns the column titles used for table display and
// export, in the same order as StatementEntry.Values.
func StatementHeaders() []string {
	return []string{"Referencia", "Observaciones", "Amount", "Source PDF", "Page"}
}

// Values returns the row values corresponding to StatementHeaders, in order.
// Note: For "Observaciones" column, returns only the date for table display.
// The full Observaciones text is available in entry.Observaciones field.
func (e StatementEntry) Values() []string {
	return []string{
		e.Referencia,
		e.Date, // Shows date in table; full Observaciones text shown in detail dialog
		e.Amount,
		e.SourcePDF,
		strconv.Itoa(e.SourcePage),
	}
}
