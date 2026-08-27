package match

import (
	"testing"

	"github.com/jolmedo/billing-reader/internal/model"
)

func TestCompare(t *testing.T) {
	transfers := []model.Transfer{
		{TransactionID: "MM604W2KUM987"},     // matched, exact case
		{TransactionID: "mm604w6kqx987"},     // matched, case-insensitive
		{TransactionID: "  MM604X6NHV987  "}, // matched, needs trimming
		{TransactionID: "NOTINSTATEMENT123"}, // transfer-only
		{TransactionID: ""},                  // transfer-only (no ID recovered)
	}
	entries := []model.StatementEntry{
		{Referencia: "MM604W2KUM987", SourcePage: 12},
		{Referencia: "MM604W6KQX987", SourcePage: 3},
		{Referencia: "MM604X6NHV987", SourcePage: 40},
		{Referencia: "KW601HNVLR999", SourcePage: 79}, // statement-only
	}

	res := Compare(transfers, entries)

	if len(res.Matched) != 3 {
		t.Errorf("Matched = %d, want 3: %+v", len(res.Matched), res.Matched)
	}
	if len(res.TransferOnly) != 2 {
		t.Errorf("TransferOnly = %d, want 2: %+v", len(res.TransferOnly), res.TransferOnly)
	}
	if len(res.StatementOnly) != 1 {
		t.Fatalf("StatementOnly = %d, want 1: %+v", len(res.StatementOnly), res.StatementOnly)
	}
	if res.StatementOnly[0].Referencia != "KW601HNVLR999" {
		t.Errorf("StatementOnly[0] = %q, want KW601HNVLR999", res.StatementOnly[0].Referencia)
	}

	if res.Matched[0].StatementPage != 12 {
		t.Errorf("Matched[0].StatementPage = %d, want 12", res.Matched[0].StatementPage)
	}
	if transfers[0].StatementPage != 12 {
		t.Errorf("original slice StatementPage = %d, want 12 (Compare should write it back)", transfers[0].StatementPage)
	}
	if transfers[3].StatementPage != 0 {
		t.Errorf("unmatched transfer StatementPage = %d, want 0", transfers[3].StatementPage)
	}

	ids := res.MatchedIDs()
	for _, want := range []string{"MM604W2KUM987", "MM604W6KQX987", "MM604X6NHV987"} {
		if !ids[want] {
			t.Errorf("MatchedIDs() missing %q", want)
		}
	}
}

func TestCompare_Empty(t *testing.T) {
	res := Compare(nil, nil)
	if len(res.Matched) != 0 || len(res.TransferOnly) != 0 || len(res.StatementOnly) != 0 {
		t.Errorf("expected all-empty result for empty input, got %+v", res)
	}
}
