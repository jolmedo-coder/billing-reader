// Package match cross-references Transfer records (from SMS screenshots)
// against StatementEntry records (from an "Estado de Cuenta" PDF) by
// transaction reference code. Amounts are deliberately not used as a match
// key: statement amounts are sometimes net of a bank commission while the
// SMS-derived amount is the gross transferred amount, so they can
// legitimately differ for the same transaction.
package match

import (
	"strings"

	"github.com/jolmedo/billing-reader/internal/model"
)

// Result splits transfers and statement entries into three sets based on
// whether their transaction reference code appears in the other dataset.
type Result struct {
	Matched       []model.Transfer       // in both files
	TransferOnly  []model.Transfer       // only in the Transfers (SMS) file
	StatementOnly []model.StatementEntry // only in the Estado de Cuenta file
}

// MatchedIDs is the set of normalized transaction codes present in both
// datasets, exposed so callers (e.g. the UI) can decide per-row styling
// without recomputing the comparison.
func (r Result) MatchedIDs() map[string]bool {
	ids := make(map[string]bool, len(r.Matched))
	for _, t := range r.Matched {
		ids[normalize(t.TransactionID)] = true
	}
	return ids
}

// Compare cross-references transfers and statement entries by their
// transaction reference code (Transfer.TransactionID vs
// StatementEntry.Referencia), normalized by trimming whitespace and
// upper-casing.
func Compare(transfers []model.Transfer, entries []model.StatementEntry) Result {
	statementPages := make(map[string]int, len(entries))
	for _, e := range entries {
		key := normalize(e.Referencia)
		if key == "" {
			continue
		}
		if _, exists := statementPages[key]; !exists {
			statementPages[key] = e.SourcePage
		}
	}

	var res Result
	matchedRefs := make(map[string]bool)
	for i, t := range transfers {
		t.StatementPage = 0
		key := normalize(t.TransactionID)
		if key != "" {
			if page, ok := statementPages[key]; ok {
				t.StatementPage = page
				res.Matched = append(res.Matched, t)
				matchedRefs[key] = true
				transfers[i] = t
				continue
			}
		}
		transfers[i] = t
		res.TransferOnly = append(res.TransferOnly, t)
	}

	for _, e := range entries {
		key := normalize(e.Referencia)
		if key == "" || !matchedRefs[key] {
			res.StatementOnly = append(res.StatementOnly, e)
		}
	}

	return res
}

func normalize(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}
