# billing-reader

A desktop app (Go + [Fyne](https://fyne.io/)) that scans PDF files and image files containing
photos/screenshots of Banco Metropolitano bank-transfer SMS messages,
extracts the transfer details via OCR + pattern matching, and lets you
export the results to CSV or XLSX.

**Features:**
- **PDF and image file support** — process PDF files, JPG, JPEG, and PNG images
- **Parallel OCR processing** with automatic worker pool sizing based on system resources
- **Cancellable scans** — stop processing at any time
- **Real-time progress tracking** and timing
- **Comprehensive logging** to file for debugging
- **Incremental scanning** — only new files are processed; cached results are reused
- **Estado de Cuenta reports** — analyze bank statement data with built-in reports for debits and large transactions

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

- **Transfer files (PDFs and images):** You can add files individually or by folder.
  - **Add Transfers PDF...** opens a file dialog for single PDF file selection.
  - **Add Transfer Image...** opens a file dialog for single image file selection (JPG, JPEG, PNG).
  - **Add PDFs Folder...** opens a folder dialog and automatically adds all `.pdf`
    files from that folder (non-recursive).
  - **Add Images Folder...** opens a folder dialog and automatically adds all image
    files (`.jpg`, `.jpeg`, `.png`) from that folder (non-recursive).
  - The app asks whether to **append** or **replace** the current list when files are already selected.
  - Scan uses parallel processing with multiple workers (automatically sized
    based on available CPU cores and RAM).
  - Workers automatically detect file type: PDFs are rendered to images first, images are processed directly.
  - Only files not already in memory are OCR'd; cached results are reused.
  - Removing a file drops its rows without re-scanning the rest.
  - The status bar shows the count, not the filenames.
  - **Manage Transfers...** lists the names in a scrollable dialog so you
    can discard one, several, or all of them.
  - **Scan** stays disabled until at least one transfer file and one
    "Estado de Cuenta" are loaded. Clicking **Scan** again with the same
    files shows that there is nothing to do.
  - **Cancel** button appears during scanning to stop processing early.
- **"Estado de Cuenta":** only one file at a time. Choosing a new file
  **replaces** the current one (after confirmation). **Discard "Estado de
  Cuenta"** removes it. As soon as a statement is selected, the app reads
  the first and last pages and shows **Fecha de emisión**, **Cuenta**,
  **Rango de fecha solicitado**, **Saldo anterior**, **Saldo contable**,
  and **Saldo disponible** next to the action buttons. That summary
  updates when you replace or discard the file. A timer below shows elapsed/completed time during and after scans.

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

### Quick Build (Without Version Info)

```bash
go build -o TransferMatcher ./cmd/billing-reader
```

### Recommended Build (With Git Version Info)

Use the provided build script to automatically inject git version information
(tag, branch, commit hash, and build date) into the About dialog:

**Linux/macOS:**
```bash
./build.sh
```

**Windows:**
```batch
build.bat
```

The build script automatically:
- Detects the latest git tag (or uses `v0.1.0` if none exists)
- Captures the current branch and commit hash
- Records the build date and time
- Embeds all this information using Go's `-ldflags` at build time

This information is displayed in **Help → About TransferMatcher**.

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

1. Add transfer files (PDFs or images):
   - **File** → **Add Transfers PDF...** to select a single PDF file
   - **File** → **Add Transfer Image...** to select a single image file (JPG, JPEG, PNG)
   - **File** → **Add PDFs Folder...** to select all PDFs from a folder at once
   - **File** → **Add Images Folder...** to select all images from a folder at once
   - If transfer files are already selected, choose **Append** or **Replace all**
   - The status bar shows how many files are loaded, not their names
2. Use **File** → **Manage Transfers...** to discard one, several, or all transfer files
3. Optionally use **Estado de Cuenta** → **Add/Replace...** to load a single
   bank statement. A new selection replaces the previous one. Header and
   closing-balance fields appear in the UI. Use **Estado de Cuenta** → **Discard**
   to remove it.
4. Click **Scan** → **Start** (enabled only when at least one transfer file and one
   "Estado de Cuenta" are loaded). The app automatically uses multiple CPU
   cores for parallel processing. New Transfers PDFs are rasterized and
   OCR'd; files already scanned stay in memory. The statement is
   text-extracted and parsed. If you click **Scan → Start** again with the same
   files, a message says there is nothing to do. Click **Scan → Cancel** during
   processing to stop early.
5. After scanning completes, a summary dialog shows duration, file counts,
   and match statistics. Use **Help → View Logs** (or click **View Logs** in
   the summary dialog) to see detailed logs.
6. Review the table: only Transfers rows appear. Matches are bold green.
   **PageTr** is the page in the transfer file; **PageEC** is the page in
   the "Estado de Cuenta" for a match. The Source PDF column shows the
   filename; hover it to see the full path.
   Duplicate transaction IDs across overlapping screenshots are de-duplicated.
7. Use **Export** menu to select **Matched** or **Transfers only**, then
   **Export CSV...** or **Export XLSX...**.
8. Use **Reports** menu to analyze Estado de Cuenta data:
   - **Debits (Movimiento < 0)** - Shows all negative transactions (outgoing payments)
   - **Large Transactions (>= $15,000)** - Shows all transactions of $15,000 or more
   - Reports automatically update when a new Estado de Cuenta file is loaded

## Logging

The app logs detailed information to `./logs/billing-reader-YYYY-MM-DD-HH-MM-SS.log`
in the same directory as the executable. Logs include:

- Session start and system resource detection
- File selection and scan events
- Per-file processing status and timing
- Errors and warnings
- Match statistics and completion summary

Use **Help → View Logs** from the menu or click **View Logs** in the post-scan
summary dialog to open the log file. Logs are useful for troubleshooting
failed scans or understanding which files had issues.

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
