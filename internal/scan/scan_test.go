package scan

import (
	"testing"

	"github.com/jolmedo/billing-reader/internal/model"
)

func TestDedupe(t *testing.T) {
	in := []model.Transfer{
		{TransactionID: "A1", SourcePage: 1},
		{TransactionID: "A2", SourcePage: 1},
		{TransactionID: "A1", SourcePage: 2}, // overlapping screenshot repeat
		{TransactionID: "", SourcePage: 2},   // unrecognized ID, always kept
		{TransactionID: "", SourcePage: 3},
	}

	out := Dedupe(in)

	if len(out) != 4 {
		t.Fatalf("expected 4 transfers after dedupe, got %d: %+v", len(out), out)
	}
	ids := map[string]int{}
	for _, t := range out {
		ids[t.TransactionID]++
	}
	if ids["A1"] != 1 {
		t.Errorf("expected A1 to appear once, appeared %d times", ids["A1"])
	}
	if ids["A2"] != 1 {
		t.Errorf("expected A2 to appear once, appeared %d times", ids["A2"])
	}
	if ids[""] != 2 {
		t.Errorf("expected both empty-ID records kept, got %d", ids[""])
	}
}

func TestProgressFraction(t *testing.T) {
	// First of two files, last page: half of the overall work.
	got := progressFraction(1, 2, 10, 10, "ocr")
	if got != 0.5 {
		t.Errorf("end of first file = %v, want 0.5", got)
	}
	// Start rendering the second file: must drop back from 100% of file 1.
	got = progressFraction(2, 2, 0, 0, "rendering")
	if got != 0.5 {
		t.Errorf("rendering second file = %v, want 0.5", got)
	}
	got = progressFraction(2, 2, 5, 10, "ocr")
	if got != 0.75 {
		t.Errorf("mid second file = %v, want 0.75", got)
	}
	got = progressFraction(2, 2, 10, 10, "ocr")
	if got != 1 {
		t.Errorf("end of second file = %v, want 1", got)
	}
	if progressFraction(1, 1, 0, 0, "done") != 1 {
		t.Errorf("done should be 1")
	}
}

func TestCombine_ReDedupeAfterRemove(t *testing.T) {
	cache := map[string][]model.Transfer{
		"/a.pdf": {{TransactionID: "A1", SourcePDF: "/a.pdf"}},
		"/b.pdf": {
			{TransactionID: "A1", SourcePDF: "/b.pdf"},
			{TransactionID: "B1", SourcePDF: "/b.pdf"},
		},
	}
	both := Combine([]string{"/a.pdf", "/b.pdf"}, cache)
	if len(both) != 2 {
		t.Fatalf("both files: got %d rows, want 2 (A1 from a, B1 from b)", len(both))
	}
	if both[0].SourcePDF != "/a.pdf" || both[0].TransactionID != "A1" {
		t.Errorf("first row = %+v, want A1 from /a.pdf", both[0])
	}
	if both[1].TransactionID != "B1" {
		t.Errorf("second row ID = %q, want B1", both[1].TransactionID)
	}

	onlyB := Combine([]string{"/b.pdf"}, cache)
	if len(onlyB) != 2 {
		t.Fatalf("after removing a: got %d rows, want 2 (A1 and B1 from b)", len(onlyB))
	}
	ids := []string{onlyB[0].TransactionID, onlyB[1].TransactionID}
	if ids[0] != "A1" || ids[1] != "B1" {
		t.Errorf("after remove a: %v, want [A1 B1] from /b.pdf", ids)
	}
	for _, row := range onlyB {
		if row.SourcePDF != "/b.pdf" {
			t.Errorf("remaining row SourcePDF = %q, want /b.pdf", row.SourcePDF)
		}
	}
}

func TestValuesShowsBasename(t *testing.T) {
	tr := model.Transfer{SourcePDF: "/home/user/PDFs/Transf 9 agosto.pdf", SourcePage: 1}
	got := tr.Values()[model.ColumnSourcePDF]
	if got != "Transf 9 agosto.pdf" {
		t.Errorf("Source PDF column = %q, want basename", got)
	}
}
