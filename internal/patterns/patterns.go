// Package patterns extracts structured Transfer records from OCR'd text
// using regular expressions tuned against real Banco Metropolitano SMS
// screenshots. Two message shapes are recognized:
//
// Pattern A ("sent"): a self-transfer confirmation block, e.g.
//
//	Banco Metropolitano:  La Transferencia fue completada.
//	 Fecha: 9/8/2026
//	 Beneficiario: 0525XXXXXXXX6818
//	 Ordenante: CUP
//	 Monto: 3300.00 CUP
//	 Nro. Transaccion: MM604XK8DH987
//	 Saldo restante: CR 27835.43 CUP
//
// Pattern B ("received"): an incoming-transfer notification, e.g.
//
//	El titular del telefono 5352940866 le ha realizado una transferencia a
//	la cuenta 0525045000146818 de 500.00 CUP. Nro. Transaccion
//	MM604XLNRE987. Fecha: 9/8/2026.
//
// or, when the sender isn't named:
//
//	Se ha realizado una transferencia a la cuenta 0525045000146818 de
//	2710.00 CUP. Nro. Transaccion MM604XLO5W987. Fecha: 9/8/2026.
//
// Because the source text comes from OCR of photos/screenshots, fields are
// extracted independently within a window around each message "anchor"
// rather than with one rigid end-to-end regex, so that OCR noise, extra
// line breaks, or missing punctuation in one field don't prevent the rest
// of the fields from being recovered.
package patterns

import (
	"sort"
	"strings"

	"github.com/jolmedo/billing-reader/internal/model"
	"regexp"
)

// How far past a message anchor to look for its fields. This is wide enough
// to cover the full text of one SMS bubble, but gets clamped at the start of
// the next detected message so fields are never stolen across bubbles.
const lookforward = 500

var (
	reAnchorSent = regexp.MustCompile(`(?i)Transferencia\s+fue\s+completada`)

	// The phone number, when present, is captured directly on the anchor so
	// that the anchor's start position is the true start of the message
	// (rather than the "realizado una transferencia" phrase in the middle
	// of it) — otherwise a preceding lookback window could bleed into the
	// previous message's own trailing fields.
	reAnchorReceived = regexp.MustCompile(`(?i)(?:El\s+titular\s+del\s+telefono\s+(\d+)\s+le\s+ha\s+realizado|Se\s+ha\s+realizado)\s+una\s+transferencia`)

	reFecha        = regexp.MustCompile(`(?i)Fecha:?\s*(\d{1,2}/\d{1,2}/\d{2,4})`)
	reBeneficiario = regexp.MustCompile(`(?i)Beneficiario:?\s*([0-9A-Za-z]{6,})`)
	reOrdenante    = regexp.MustCompile(`(?i)Ordenante:?\s*(\S+)`)
	reMonto        = regexp.MustCompile(`(?i)Monto:?\s*([\d.,]+)\s*(\w+)`)
	reNroTxSent    = regexp.MustCompile(`(?i)Nro\.?\s*Transacc?i[oó]n:?\s*([A-Za-z0-9]+)`)
	reSaldo        = regexp.MustCompile(`(?i)Saldo\s+restante:?\s*([A-Za-z]{0,4})\s*([\d.,]+)\s*(\w*)`)

	reCuenta    = regexp.MustCompile(`(?i)cuenta\s+([0-9]{6,})`)
	reDeMonto   = regexp.MustCompile(`(?i)\bde\s+([\d.,]+)\s+(\w+)\b`)
	reNroTxRecv = regexp.MustCompile(`(?i)Nro\.?\s*Transacc?i[oó]n\.?\s*([A-Za-z0-9]+)`)
)

type anchor struct {
	start int
	end   int
	kind  model.Kind
	phone string // captured from the anchor match itself, Pattern B only
}

// ParseText scans OCR'd text from a single PDF page and returns every bank
// transfer record it can recognize, tagged with its source PDF and page
// number for traceability.
func ParseText(text, sourcePDF string, pageNum int) []model.Transfer {
	anchors := findAnchors(text)

	results := make([]model.Transfer, 0, len(anchors))
	for i, a := range anchors {
		window := windowAround(text, anchors, i)

		t := model.Transfer{
			SourcePDF:  sourcePDF,
			SourcePage: pageNum,
			Kind:       a.kind,
		}
		if m := reFecha.FindStringSubmatch(window); m != nil {
			t.Date = m[1]
		}

		switch a.kind {
		case model.KindSent:
			fillSent(&t, window)
		case model.KindReceived:
			fillReceived(&t, window, a)
		}

		// An anchor with no recoverable amount or transaction ID is
		// almost certainly a false positive (e.g. stray OCR text); skip it.
		if t.Amount == "" && t.TransactionID == "" {
			continue
		}
		results = append(results, t)
	}
	return results
}

func fillSent(t *model.Transfer, window string) {
	if m := reBeneficiario.FindStringSubmatch(window); m != nil {
		t.Account = m[1]
	}
	if m := reOrdenante.FindStringSubmatch(window); m != nil {
		t.Ordenante = m[1]
	}
	if m := reMonto.FindStringSubmatch(window); m != nil {
		t.Amount = m[1]
		t.Currency = m[2]
	}
	if m := reNroTxSent.FindStringSubmatch(window); m != nil {
		t.TransactionID = m[1]
	}
	if m := reSaldo.FindStringSubmatch(window); m != nil {
		t.RemainingBal = strings.TrimSpace(strings.Join(
			filterEmpty(m[1], m[2], m[3]), " "))
	}
}

func fillReceived(t *model.Transfer, window string, a anchor) {
	t.Phone = a.phone
	if m := reCuenta.FindStringSubmatch(window); m != nil {
		t.Account = m[1]
	}
	if m := reDeMonto.FindStringSubmatch(window); m != nil {
		t.Amount = m[1]
		t.Currency = m[2]
	}
	if m := reNroTxRecv.FindStringSubmatch(window); m != nil {
		t.TransactionID = m[1]
	}
}

func filterEmpty(parts ...string) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// findAnchors locates every occurrence of either message pattern's
// distinguishing phrase, sorted by position in the text.
func findAnchors(text string) []anchor {
	var anchors []anchor
	for _, m := range reAnchorSent.FindAllStringIndex(text, -1) {
		anchors = append(anchors, anchor{start: m[0], end: m[1], kind: model.KindSent})
	}
	for _, m := range reAnchorReceived.FindAllStringSubmatchIndex(text, -1) {
		a := anchor{start: m[0], end: m[1], kind: model.KindReceived}
		if len(m) >= 4 && m[2] != -1 && m[3] != -1 {
			a.phone = text[m[2]:m[3]]
		}
		anchors = append(anchors, a)
	}
	sort.Slice(anchors, func(i, j int) bool { return anchors[i].start < anchors[j].start })
	return anchors
}

// windowAround returns the slice of text surrounding anchors[i] that fields
// should be searched in, clamped so it never crosses into a neighboring
// anchor's territory. Both anchor patterns are constructed so that a.start
// is the true start of the message (including any sender-identifying
// prefix), so no backward lookback is needed here.
func windowAround(text string, anchors []anchor, i int) string {
	a := anchors[i]

	start := a.start
	if i > 0 && anchors[i-1].end > start {
		start = anchors[i-1].end
	}

	end := a.end + lookforward
	if end > len(text) {
		end = len(text)
	}
	if i+1 < len(anchors) && anchors[i+1].start < end {
		end = anchors[i+1].start
	}

	return text[start:end]
}
