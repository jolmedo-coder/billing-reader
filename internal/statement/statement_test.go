package statement

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jolmedo/billing-reader/internal/model"
)

// sampleText is real `pdftotext -layout` output captured from
// estado_de_cuenta_11-08-2026.pdf, trimmed to a representative excerpt. It
// deliberately includes:
//   - a plain VENCTO row (code+amount alone on their line)
//   - a VENCTO row where trailing text shares the code+amount line
//   - a VENCTO row with a wrapped commission deduction
//   - a page break (form feed) in the middle of a row, with the next
//     page's repeated table header immediately after it
//   - a cod_origen row with no VENCTO date at all
//   - a cod_origen row whose Referencia line has extra trailing text
const sampleText = `         Banco Metropolitano S.A. - Sucursal

Fecha contable   Referencia       Observaciones                                                      Movimientos


     01/08/26
                               [VENCTO-02/08/2026] TRANSFERENCIA EMITIDA POR BANCA
                               MÓVIL Tarjeta #: 95XXXXXXX7 ID:0525045000146818 TS:07-
                               Transferencia INF_RECIBO: TRANSFERENCIA A TERCEROS
                               MEDIANTE CUENTA ESTANDARIZADA CUENTA ORIGEN:
                 MM604W2KUM987                                                                    $ 39.000,00
                               40313180193939 IMPORTE Y MONEDA A TRANSFERIR:
                               39000.00 CUP MOVIL:5352369431

                                CREDITO RECIBIDO POR CORREO ELECTRONICO
                               [VENCTO-03/08/2026] TRANSFERENCIA EMITIDA POR BANCA
                               MÓVIL Tarjeta #: 95XXXXXXX4 ID:0525045000146818 TS:07-
                               Transferencia INF_RECIBO: TRANSFERENCIA A TERCEROS
                  MM604W6KQX987 MEDIANTE CUENTA ESTANDARIZADA CUENTA ORIGEN:                      $ 4.140,00
                               40311251633869 IMPORTE Y MONEDA A TRANSFERIR:
                               4140.00 CUP MOVIL:5355575754

                                  CREDITO RECIBIDO POR CORREO ELECTRONICO

          DE EXISTIR CUALQUIER TIPO DE DISCREPANCIA CON LO REFLEJADO EN SU ESTADO DE CUENTA UD.
                          DISPONE DE 10 DÍAS HÁBILES PARA CUALQUIER RECLAMACIÓN.

                                                                                             Página 1 de 80
` + "\f" + `Fecha contable   Referencia     Observaciones                                                  Movimientos

                               [VENCTO-11/08/2026] TRANSFERENCIA EMITIDA POR BANCA
                               MÓVIL Tarjeta #: 95XXXXXXX9 ID:0525045000146818 TS:07-
                               Transferencia INF_RECIBO: TRANSFERENCIA A TERCEROS
                               MEDIANTE CUENTA ESTANDARIZADA DESCUENTO comisión
                 MM604X6NHV987                                                            $ 4.563,20
                               36.800 CUENTA ORIGEN: 40311252373985 IMPORTE Y
                               MONEDA A TRANSFERIR: 4600.00 CUP MOVIL:5356856909

                                CREDITO RECIBIDO POR CORREO ELECTRONICO
                               [cod_origen:06]Referecia MT-KW601HNVLR999
                               Moneda-CUP
                               Importe-2420.00
                               Sucursal del ordenante-999
                               Número de cuenta del ordenante-0699912003505513
                               Información           del           ordenante-YE60071022960|@|80|@
                               TRANSFERENCIA | NOMBRE:ANGELICA S. DIAZ PLANAS| DIR: |
                               CI:58082802113 | TARJETA RED:9204069994648590
                 KW601HNVLR999                                                                        $ 2.420,00
                               Sucursal del beneficiario-250
                               Número de Cuenta del beneficiario-0525045000146818
                               informacion    del    beneficiario-NOMBRE:     |   DIR:  |   CI:  |
                               REF_EXTERN:5176488390
                               Detalle Pago-"TRANSFERENCIA EMITIDA POR BANCA MOVIL DE
                               BANDEC"
                               Detalle gastos-SHA
                               Tasa de Cambio-0.00000
                               [cod_origen:12]Referecia MT-98026A3358602
                               Moneda-CUP
                 98026A3358602 Importe-1765.76                                                       $ 1.765,76
                               Sucursal del ordenante-997
                               Número de cuenta del ordenante-9205129974417157

         DE EXISTIR CUALQUIER TIPO DE DISCREPANCIA CON LO REFLEJADO EN SU ESTADO DE CUENTA UD.
                         DISPONE DE 10 DÍAS HÁBILES PARA CUALQUIER RECLAMACIÓN.

                                                                                                 Página 79 de 80
`

func TestParseText(t *testing.T) {
	entries := ParseText(sampleText, "estado.pdf")

	want := []model.StatementEntry{
		{Referencia: "MM604W2KUM987", Date: "02/08/2026", Amount: "39000.00", SourcePDF: "estado.pdf", SourcePage: 1},
		{Referencia: "MM604W6KQX987", Date: "03/08/2026", Amount: "4140.00", SourcePDF: "estado.pdf", SourcePage: 1},
		{Referencia: "MM604X6NHV987", Date: "11/08/2026", Amount: "4563.20", SourcePDF: "estado.pdf", SourcePage: 2},
		{Referencia: "KW601HNVLR999", Date: "", Amount: "2420.00", SourcePDF: "estado.pdf", SourcePage: 2},
		{Referencia: "98026A3358602", Date: "", Amount: "1765.76", SourcePDF: "estado.pdf", SourcePage: 2},
	}

	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(entries), len(want), entries)
	}
	for i, w := range want {
		if entries[i] != w {
			t.Errorf("[%d] = %+v, want %+v", i, entries[i], w)
		}
	}
}

func TestNormalizeAmount(t *testing.T) {
	cases := map[string]string{
		"39.000,00": "39000.00",
		"800,00":    "800.00",
		"1.765,76":  "1765.76",
		"4.563,20":  "4563.20",
	}
	for in, want := range cases {
		if got := normalizeAmount(in); got != want {
			t.Errorf("normalizeAmount(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseText_NoAnchors(t *testing.T) {
	if got := ParseText("nothing relevant here", "x.pdf"); got != nil {
		t.Errorf("expected nil for text with no anchors, got %+v", got)
	}
}

const sampleHeaderFooter = `         Banco Metropolitano S.A. - Sucursal



                                                                                 Fecha de emisión:      11/08/2026

SISTEMA SABIC - SUCURSAL 907 CENTRO: 9077                                        Cuenta:        0525045000146818

MPM MONTEFREDDO SRL                                        Rango de fecha solicitado:      01-08-2026 - 10-08-2026



                                                                    Saldo Anterior:                  $ 1.712.108,18


Fecha contable   Referencia       Observaciones                                                      Movimientos
                               [VENCTO-02/08/2026] TRANSFERENCIA EMITIDA POR BANCA
                 MM604W2KUM987                                                                    $ 39.000,00
                               MEDIANTE CUENTA ESTANDARIZADA CUENTA ORIGEN:
` + "\f" + `Fecha contable   Referencia     Observaciones                                                      Movimientos

                               [cod_origen:06]Referecia MT-KW601HNVLR999
                 KW601HNVLR999                                                                        $ 2.420,00


                                                                                     Saldo contable: $ 4.169.131,16

                                                                                   Saldo disponible: $ 4.169.131,16

                                                                           Solicitado por: ERNESTO RIVERON CRUZ
`

func TestParseInfo(t *testing.T) {
	got := ParseInfo(sampleHeaderFooter)
	want := model.StatementInfo{
		Issued:           "11/08/2026",
		Account:          "0525045000146818",
		DateRange:        "01-08-2026 - 10-08-2026",
		PreviousBalance:  "$ 1.712.108,18",
		BookBalance:      "$ 4.169.131,16",
		AvailableBalance: "$ 4.169.131,16",
	}
	if got != want {
		t.Errorf("ParseInfo() = %+v, want %+v", got, want)
	}
}

func TestParseInfo_IgnoresBodyCuentaOrigen(t *testing.T) {
	// Account must come from the first-page "Cuenta:" field, not from
	// "CUENTA ORIGEN:" in a transfer row, and balances must come from
	// the last page rather than an earlier one.
	got := ParseInfo(sampleHeaderFooter)
	if got.Account != "0525045000146818" {
		t.Errorf("Account = %q, want the header Cuenta field", got.Account)
	}
}

func TestParseInfo_Empty(t *testing.T) {
	if !ParseInfo("nothing here").Empty() {
		t.Error("expected empty StatementInfo for unrelated text")
	}
}

func TestStatementInfoDisplay(t *testing.T) {
	empty := model.StatementInfo{}
	if empty.Display() != "No Estado de Cuenta loaded." {
		t.Errorf("empty Display() = %q", empty.Display())
	}
	info := ParseInfo(sampleHeaderFooter)
	got := info.Display()
	for _, want := range []string{
		"Fecha de emisión: 11/08/2026",
		"Cuenta: 0525045000146818",
		"Rango de fecha solicitado: 01-08-2026 - 10-08-2026",
		"Saldo anterior: $ 1.712.108,18",
		"Saldo contable: $ 4.169.131,16",
		"Saldo disponible: $ 4.169.131,16",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Display() missing %q in %q", want, got)
		}
	}
}

func TestExtractInfo_SamplePDF(t *testing.T) {
	path := filepath.Join("..", "..", "PDFs", "estado_de_cuenta_11-08-2026.pdf")
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample Estado de Cuenta PDF not present")
	}
	got, err := ExtractInfo(path)
	if err != nil {
		t.Fatalf("ExtractInfo: %v", err)
	}
	want := model.StatementInfo{
		Issued:           "11/08/2026",
		Account:          "0525045000146818",
		DateRange:        "01-08-2026 - 10-08-2026",
		PreviousBalance:  "$ 1.712.108,18",
		BookBalance:      "$ 4.169.131,16",
		AvailableBalance: "$ 4.169.131,16",
	}
	if got != want {
		t.Errorf("ExtractInfo() = %+v, want %+v", got, want)
	}
}

func TestParseText_PageAttribution(t *testing.T) {
	// Sanity check that every page-1 entry precedes every page-2 entry in
	// the sample, i.e. page numbers are monotonically non-decreasing.
	entries := ParseText(sampleText, "estado.pdf")
	for i := 1; i < len(entries); i++ {
		if entries[i].SourcePage < entries[i-1].SourcePage {
			t.Errorf("page numbers not monotonic at index %d: %+v then %+v", i, entries[i-1], entries[i])
		}
	}
	if !strings.Contains(sampleText, "\f") {
		t.Fatal("sample text must contain a form feed for this test to be meaningful")
	}
}
