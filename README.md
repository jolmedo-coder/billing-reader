# billing-reader

A desktop app (Go + [Fyne](https://fyne.io/)) that scans PDF files containing
photos/screenshots of Banco Metropolitano bank-transfer SMS messages,
extracts the transfer details via OCR + pattern matching, and lets you
export the results to CSV or XLSX.

It recognizes two message shapes:

- **Sent** — an outgoing-transfer confirmation block (`Fecha`, `Beneficiario`,
  `Ordenante`, `Monto`, `Nro. Transaccion`, `Saldo restante`).
- **Received** — an incoming-transfer notification ("El titular del telefono
  ... le ha realizado una transferencia..." / "Se ha realizado una
  transferencia...").

Because the PDFs are made of photos/screenshots with no text layer, every
page is rasterized and run through Tesseract OCR before pattern matching.
OCR is best-effort: noisy source photos (glare, blur, cracked screens) can
produce misread characters, especially in alphanumeric transaction IDs.

## Cross-referencing against an "Estado de Cuenta" statement

The app can also load a bank-issued **Estado de Cuenta** PDF (a generated
report, e.g. from JasperReports — a real text layer, no OCR needed) and
cross-reference its transactions against the SMS-derived transfers.

Matching is always **one or more Transfers PDFs against a single Estado de
Cuenta file**:

- Each statement row's `Referencia` code is compared against each transfer's
  `Nro. Transaccion` (transaction ID), normalized (trimmed, case-insensitive).
  **Matching is by code only, not by amount or date** — statement amounts
  are sometimes net of a bank commission while the SMS amount is the gross
  transferred amount, so they can legitimately differ for the same
  transaction.
- The statement's `[VENCTO-dd/mm/yyyy]` date is extracted when present. Some
  statement row shapes (interbank transfers marked `[cod_origen:NN]`) have
  no VENCTO date at all; those rows are still parsed, just with an empty
  date.
- The results table shows **only transfers from the Transfers PDF(s)**.
  Transfers found in the statement are shown **bold and green**. Statement
  rows that do not appear in any Transfers file are neither shown nor
  exported.
- Export lets you pick one of two sets: **matched** (in both files) or
  **transfers-only** (in the Transfers file(s) but not in the statement).
  Each set can be saved as CSV or XLSX.

File selection rules:

- **Transfers PDFs:** You can add files individually or all PDFs from a folder.
  - **Add Transfers PDF...** opens a file dialog for single-file selection
    (the same control as Estado de Cuenta). Click it again to add another;
    the app asks whether to **append** or **replace** the current list.
  - **Add Folder...** opens a folder dialog and automatically adds all `.pdf`
    files from that folder (non-recursive). The same append/replace dialog
    appears if files are already selected.
  - Scan OCRs only files that are not already in memory; removing a file
    drops its rows without re-scanning the rest. The status bar shows the
    count, not the filenames.
  - **Manage Transfers...** lists the names in a scrollable dialog so you
    can discard one, several, or all of them.
  - **Scan** stays disabled until at least one Transfers PDF and one
    Estado de Cuenta are loaded. Clicking **Scan** again with the same
    files shows that there is nothing to do.
- **Estado de Cuenta:** only one file at a time. Choosing a new file
  **replaces** the current one (after confirmation). **Discard Estado de
  Cuenta** removes it. As soon as a statement is selected, the app reads
  the first and last pages and shows **Fecha de emisión**, **Cuenta**,
  **Rango de fecha solicitado**, **Saldo anterior**, **Saldo contable**,
  and **Saldo disponible** next to the action buttons. That summary
  updates when you replace or discard the file.

## System dependencies

These must be installed and on `PATH` (or discoverable via `pkg-config` for
the cgo dependency) before building or running:

- **Go** 1.24+
- **poppler-utils** — provides `pdftoppm` (rasterizes transfer-PDF pages for
  OCR) and `pdftotext` (extracts text from Estado de Cuenta PDFs).
  - Arch/Manjaro: `sudo pacman -S poppler`
  - Debian/Ubuntu: `sudo apt install poppler-utils`
- **Tesseract OCR** (5.x) with the **Spanish** language pack, since the SMS
  text is in Spanish.
  - Arch/Manjaro: `sudo pacman -S tesseract tesseract-data-spa`
  - Debian/Ubuntu: `sudo apt install tesseract-ocr tesseract-ocr-spa`
  - Also needed at build time: the Tesseract/Leptonica development headers
    (`pkg-config --exists tesseract lept` should succeed) since OCR bindings
    use cgo. On Arch these ship with the `tesseract` package itself; on
    Debian/Ubuntu install `libtesseract-dev` and `libleptonica-dev`.
- A C compiler (`gcc`/`clang`) for cgo.

## Building

```bash
go build -o billing-reader ./cmd/billing-reader
```

## Running

```bash
./billing-reader
```

End-user instructions (how to pick files, scan, read green matches, and
export) are in:

- [docs/USER_MANUAL.md](docs/USER_MANUAL.md) (English)
- [docs/MANUAL_DE_USUARIO.md](docs/MANUAL_DE_USUARIO.md) (Spanish)

To **build and run on Windows**, see [docs/WINDOWS.md](docs/WINDOWS.md).
Do not copy a Linux binary and rename it to `.exe`. The Windows UI uses a
dark theme; Linux follows the system theme.

In short, from the app:

1. Add Transfers PDFs:
   - Click **Add Transfers PDF...** to select a single `.pdf` file (same
     dialog as Estado de Cuenta). To load more, click again.
   - Click **Add Folder...** to select all PDFs from a folder at once.
   - If Transfers files are already selected, choose **Append** or
     **Replace all**. The status bar shows how many PDFs are loaded, not
     their names.
2. Use **Manage Transfers...** to discard one, several, or all Transfers
   PDFs.
3. Optionally click **Add/Replace Estado de Cuenta...** to load a single
   bank statement. A new selection replaces the previous one. Header and
   closing-balance fields appear next to the action buttons. Use
   **Discard Estado de Cuenta** to remove it.
4. Click **Scan** (enabled only when at least one Transfers PDF and one
   Estado de Cuenta are loaded). New Transfers PDFs are rasterized and
   OCR'd; files already scanned stay in memory. The statement is
   text-extracted and parsed. If you click **Scan** again with the same
   files, a message says there is nothing to do.
5. Review the table: only Transfers rows appear. Matches are bold green.
   **PageTr** is the page in the Transfers PDF; **PageEC** is the page in
   the Estado de Cuenta for a match. The Source PDF column shows the
   filename; hover it to see the full path.
   Duplicate transaction IDs across overlapping screenshots are de-duplicated.
6. Pick **Matched** or **Transfers only**, then **Export CSV...** or
   **Export XLSX...**.

## Running tests

```bash
go test ./...
```

The `internal/patterns`, `internal/scan`, `internal/statement`, and
`internal/match` packages have unit tests, including tests built from real
(noisy) OCR output and real `pdftotext` output captured from sample PDFs, so
the extraction regexes are validated against realistic text rather than
idealized input.

## Project layout

```
cmd/billing-reader/     Application entrypoint
docs/                   End-user manuals (English and Spanish) and Windows setup (WINDOWS.md)
internal/model/         Shared Transfer / StatementEntry / StatementInfo data types
internal/pdfrender/     PDF page -> image rasterization (shells out to pdftoppm)
internal/ocr/           Image -> text (Tesseract via gosseract)
internal/patterns/      OCR text -> structured Transfer records (regex-based)
internal/scan/          Orchestrates render -> OCR -> parse -> dedupe for transfer PDFs, with progress reporting
internal/statement/     Estado de Cuenta PDF -> StatementEntry records (pdftotext-based, no OCR)
internal/match/         Cross-references Transfer vs StatementEntry by transaction code
internal/export/        Generic CSV / XLSX export for any record type
internal/ui/            Fyne desktop UI
```

## Known limitations

- OCR accuracy depends heavily on source image quality. Badly glared/blurred
  photos may fail to yield any matches on some pages, or may misread
  characters in transaction IDs.
- Extraction windows are bounded around each recognized message anchor; if
  two messages are extremely close together in the OCR'd text (unlikely in
  practice, since each is a separate chat bubble), fields could in theory
  be misattributed.
- Statement cross-referencing matches by transaction code only (exact,
  case-insensitive). If OCR misreads a transaction ID in the SMS PDF (e.g.
  a `9` read as `Q`), that transfer will not match its statement row and
  will appear as transfers-only instead of matched. Statement rows with no
  matching transfer are not shown in the table and cannot be exported.
