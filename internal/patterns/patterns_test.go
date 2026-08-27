package patterns

import (
	"testing"

	"github.com/jolmedo/billing-reader/internal/model"
)

// This text is real (English-language-model) Tesseract OCR output captured
// from page 1 of a sample "Transf 9 agosto.pdf" (Pattern A: sent-transfer
// confirmation, photographed from an iPhone). It includes typical OCR noise
// (misread characters, stray blank lines) that the parser needs to tolerate.
const sentSample = `il c?‘

PAGOXxMOVIL

puede come,
nuestros servicios de pagos a

traves del movil P e N

Banco Metropolitano: La
Transferencia fue completada.
Fecha: 9/8/2026

Beneficiario:
0525XXXXXXXX6818
Ordenante: CUP

Monto: 3300.00 CUP

Nro. Transaccion:

MMB604XK8DH987
Saldo restante: CR 27835.43
CUP
3 )
No Y. Si
QIW EIRITIYIUS I ICES

AISIDIFIGIHIJIKEEEN
®  Z X CIVI BINIME

1231 @ Q`

// Real OCR output from page 13 of the same PDF (Pattern B: received-transfer
// notifications, clean Android screenshot), containing four messages: three
// without a named sender and one with "El titular del telefono ...".
const receivedSample = `113 = 2o e sl

X 1 0O @ %

9/8/2026.

Se ha realizado una transferencia a la
cuenta 0525045000146818 de 1480.00
CUP. Nro. Transaccion MM604XMG7U987.
Fecha: 9/8/2026.

Se ha realizado una transferencia a la
cuenta 0525045000146818 de 1960.00
CUP. Nro. Transaccion MM604XMGSR987.
Fecha: 9/8/2026.

Se ha realizado una transferencia a la
cuenta 0525045000146818 de 4840.00
CUP. Nro. Transaccion MM604XMHD1987.
Fecha: 9/8/2026.

Ayer « 8:25 p.m.

El titular del telefono 5353798978 le ha
realizado una transferencia a la cuenta
0525045000146818 de 3640.00 CUP. Nro.

Transaccion MM604XN10B987. Fecha:
9/8/2026.

8:25 p.m.

El remitente no puede aceptar respuestas.
Comunicate directamente con esa persona. Mas
informacién`

func TestParseText_Sent(t *testing.T) {
	got := ParseText(sentSample, "Transf 9 agosto.pdf", 1)
	if len(got) != 1 {
		t.Fatalf("expected 1 transfer, got %d: %+v", len(got), got)
	}
	tr := got[0]
	if tr.Kind != model.KindSent {
		t.Errorf("Kind = %q, want %q", tr.Kind, model.KindSent)
	}
	if tr.Date != "9/8/2026" {
		t.Errorf("Date = %q, want %q", tr.Date, "9/8/2026")
	}
	if tr.Account != "0525XXXXXXXX6818" {
		t.Errorf("Account = %q, want %q", tr.Account, "0525XXXXXXXX6818")
	}
	if tr.Ordenante != "CUP" {
		t.Errorf("Ordenante = %q, want %q", tr.Ordenante, "CUP")
	}
	if tr.Amount != "3300.00" || tr.Currency != "CUP" {
		t.Errorf("Amount/Currency = %q/%q, want 3300.00/CUP", tr.Amount, tr.Currency)
	}
	if tr.TransactionID != "MMB604XK8DH987" {
		t.Errorf("TransactionID = %q, want %q (OCR misread M->MB is expected here)", tr.TransactionID, "MMB604XK8DH987")
	}
	if tr.RemainingBal != "CR 27835.43 CUP" {
		t.Errorf("RemainingBal = %q, want %q", tr.RemainingBal, "CR 27835.43 CUP")
	}
	if tr.SourcePDF != "Transf 9 agosto.pdf" || tr.SourcePage != 1 {
		t.Errorf("SourcePDF/Page = %q/%d, want Transf 9 agosto.pdf/1", tr.SourcePDF, tr.SourcePage)
	}
}

func TestParseText_Received(t *testing.T) {
	got := ParseText(receivedSample, "Transf 9 agosto.pdf", 13)
	if len(got) != 4 {
		t.Fatalf("expected 4 transfers, got %d: %+v", len(got), got)
	}

	wantAmounts := []string{"1480.00", "1960.00", "4840.00", "3640.00"}
	wantTxIDs := []string{"MM604XMG7U987", "MM604XMGSR987", "MM604XMHD1987", "MM604XN10B987"}
	for i, tr := range got {
		if tr.Kind != model.KindReceived {
			t.Errorf("[%d] Kind = %q, want %q", i, tr.Kind, model.KindReceived)
		}
		if tr.Account != "0525045000146818" {
			t.Errorf("[%d] Account = %q, want %q", i, tr.Account, "0525045000146818")
		}
		if tr.Amount != wantAmounts[i] || tr.Currency != "CUP" {
			t.Errorf("[%d] Amount/Currency = %q/%q, want %s/CUP", i, tr.Amount, tr.Currency, wantAmounts[i])
		}
		if tr.TransactionID != wantTxIDs[i] {
			t.Errorf("[%d] TransactionID = %q, want %q", i, tr.TransactionID, wantTxIDs[i])
		}
		if tr.Date != "9/8/2026" {
			t.Errorf("[%d] Date = %q, want 9/8/2026", i, tr.Date)
		}
	}

	if got[3].Phone != "5353798978" {
		t.Errorf("last transfer Phone = %q, want %q", got[3].Phone, "5353798978")
	}
	for i := 0; i < 3; i++ {
		if got[i].Phone != "" {
			t.Errorf("[%d] Phone = %q, want empty (no named sender)", i, got[i].Phone)
		}
	}
}
