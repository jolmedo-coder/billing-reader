// Package export writes extracted records (Transfer or StatementEntry) to
// CSV or XLSX files.
package export

import (
	"encoding/csv"
	"os"
)

// Row is implemented by any record type this package can export
// (model.Transfer, model.StatementEntry, ...).
type Row interface {
	Values() []string
}

// WriteCSV writes rows to path as a CSV file with the given header row.
func WriteCSV[T Row](path string, headers []string, rows []T) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	if err := w.Write(headers); err != nil {
		return err
	}
	for _, r := range rows {
		if err := w.Write(r.Values()); err != nil {
			return err
		}
	}
	return w.Error()
}
