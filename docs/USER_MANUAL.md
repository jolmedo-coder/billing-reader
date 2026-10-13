# TransferMatcher — User Manual

This guide explains how to use TransferMatcher to extract bank transfers from
SMS screenshot PDFs and compare them with a bank statement (*Estado de
Cuenta*).

For build instructions and technical details, see [README.md](../README.md).

## What the app does

TransferMatcher reads two kinds of PDF:

1. **Transfers PDFs** — photos or screenshots of Banco Metropolitano SMS
   messages. The app OCRs each page and extracts transfer details (date,
   amount, transaction ID, account, and so on).
2. **Estado de Cuenta** — a bank-issued account statement. The app reads
   the text layer (no OCR) and extracts each row’s reference code, VENCTO
   date when present, and amount.

It then compares **one or more Transfers PDFs** against **one Estado de
Cuenta file**, using the transaction code (`Nro. Transaccion` vs
`Referencia`).

## Starting the app

Build and run:

```bash
go build -o TransferMatcher ./cmd/billing-reader
./billing-reader
```

You need Tesseract (with Spanish data) and poppler-utils (`pdftoppm` and
`pdftotext`) installed. See the README if a scan fails with a missing-tool
error.

## Selecting Transfers files

You can work with several Transfers PDFs at once. You can add them one
at a time or all PDFs from a folder at once:

**Single-file selection:**
1. Click **Add Transfers PDF...** and choose a `.pdf` file. You can see
   the files in the folder and pick the one you want.
2. If no Transfers file is selected yet, it is added immediately.
3. To add another file, click **Add Transfers PDF...** again. If files
   are already selected, choose:
   - **Append** — keep the current list and add this file.
   - **Replace all** — discard the current list and keep only this file.
   - **Cancel** — leave the list unchanged.

**Folder selection:**
1. Click **Add Folder...** and choose a folder. All `.pdf` files in that
   folder (not including subfolders) are added.
2. If files are already selected, the same **Append**/**Replace all** dialog
   appears.

The status bar shows the number of Transfers files, not their names.
The same file cannot be added twice.

### Discarding Transfers files

Click **Manage Transfers...**:

- Check one or more files and click **Remove selected**.
- Click **Remove all** to clear every Transfers file.
- Click **Close** to leave the list unchanged.

After **Append**, click **Scan** to OCR only the new file(s). After
**Remove selected**, the table updates immediately (no Scan needed).

## Selecting the Estado de Cuenta file

Only **one** statement can be loaded at a time. Matching is always
Transfers vs that single file.

1. Click **Add/Replace Estado de Cuenta...** and choose a `.pdf` file.
2. If none is loaded, it becomes the current statement.
3. If one is already loaded, confirm **Replace** to swap it. You cannot
   append a second statement.

Click **Discard Estado de Cuenta** to unload the statement without
touching the Transfers list.

As soon as a statement is selected, a summary appears on the same row as
the action buttons: **Fecha de emisión**, **Cuenta**, **Rango de fecha
solicitado**, **Saldo anterior** (from the first page), plus **Saldo
contable** and **Saldo disponible** (from the last page). Replacing the
file refreshes that summary; discarding it clears it.

## Scanning

**Scan** stays disabled until at least one Transfers PDF **and** one
"Estado de Cuenta" file are loaded.

Click **Scan**. The app:

1. **Uses parallel processing** with multiple workers to speed up OCR.
   The number of workers is automatically determined based on your system's
   CPU cores and available memory.
2. Renders and OCRs each Transfers PDF that is not already in memory.
   Files scanned earlier are reused; only newly added files are processed.
3. Extracts the "Estado de Cuenta" rows.
4. Matches transfers to statement rows by transaction code.

**During scanning:**
- Progress shows "Processing PDFs: X of Y complete, Z in progress"
- A timer below the "Estado de Cuenta" summary shows elapsed time
- Click **Cancel** to stop processing early (partial results are kept)

**After scanning:**
- Timer shows "✓ Completed in Xm Ys"
- A summary dialog appears with:
  - Total duration
  - Number of files processed
  - Total transfers found
  - Match statistics (matched vs. transfers-only)
  - **View Logs** button to inspect detailed logs

If you click **Scan** again and the Transfers list and "Estado de Cuenta"
file have not changed, a message explains that there is nothing to do:
that scan and comparison have already been done.

Removing a Transfers file drops its rows from the table immediately and
does not re-OCR the remaining files.

Progress appears in the status bar when new PDFs are OCR'd. A large photo
PDF can take a minute or more.

## Reading the results table

The table shows **only transfers from the Transfers PDF(s)**. Columns are
Date, Phone, Account, Amount, Transaction ID, Source PDF, **PageTr** (page
in the Transfers PDF), and **PageEC** (page in the Estado de Cuenta when
the transfer was matched; empty if it was not).

The Source PDF column shows the filename. Hover it to see the full path;
move the pointer away to hide it.

- **Bold green** rows were found in the Estado de Cuenta file (same
  transaction code).
- Normal rows were **not** found in the statement.

Rows that exist only in the Estado de Cuenta (and not in any Transfers
file) are **not shown**.

Duplicate transaction IDs from overlapping screenshots are removed
automatically; the first occurrence is kept.

## Exporting

After a scan, pick a category and click **Export CSV...** or
**Export XLSX...**:

| Category | What you get |
| --- | --- |
| **Matched (in both files)** | Transfers that also appear in the Estado de Cuenta |
| **Transfers only (not in Estado de Cuenta)** | Transfers that do not appear in the statement |

There is no export of statement-only rows.

Choose a destination path in the save dialog. The default names are
`matched.csv` / `matched.xlsx` and `transfers_only.csv` /
`transfers_only.xlsx`.

## Reports

TransferMatcher includes built-in reports to analyze **Estado de Cuenta** data.
Reports are available in the **Reports** menu and work only when an Estado de
Cuenta file is loaded.

### Available Reports

**Debits (Movimiento < 0)**
- Shows all Estado de Cuenta entries with negative amounts (debits/outgoing payments)
- Displays the Referencia, VENCTO date, Amount, Source PDF, and Page
- Useful for reviewing all outgoing transactions

**Large Transactions (>= $15,000)**
- Shows all Estado de Cuenta entries with amounts of $15,000 or more
- Helps identify significant transactions quickly
- Same column format as the Debits report

### Using Reports

1. Load an Estado de Cuenta file using **Estado de Cuenta → Add/Replace...**
2. Select **Reports** from the menu bar
3. Click **Debits (Movimiento < 0)** or **Large Transactions (>= $15,000)**
4. A dialog shows the filtered results in a table with a count summary

**Important:** Reports display data from the currently loaded Estado de Cuenta.
If you load a different Estado de Cuenta file, the reports will automatically
reflect the new data the next time you run them.

If no Estado de Cuenta is loaded, the app will prompt you to load one first.

## Typical workflow

1. Add one or more Transfers PDFs (append or replace as needed).
2. Add one Estado de Cuenta file.
3. Click **Scan**.
4. Check green (matched) vs normal (transfers-only) rows.
5. Export the set you need.
6. To compare a different day: replace the statement **or** replace/
   discard Transfers files, then **Scan** again.

## Logs and Troubleshooting

The app writes detailed logs to `./logs/billing-reader-YYYY-MM-DD-HH-MM-SS.log`
in the same directory as the executable. Logs include:

- System resource detection (CPU cores, RAM)
- File selection events
- Scan progress for each PDF
- Any errors or failures
- Completion statistics

**To view logs:**
- Click **View Logs** in the post-scan summary dialog
- Or select **Help → View Logs** from the menu bar

Logs are especially useful when:
- A scan fails or produces unexpected results
- You want to see which specific files had errors
- You need to report an issue with detailed information

## Limitations

- OCR can misread characters on poor photos (glare, cracks, blur),
  especially in transaction IDs. A misread ID will not match the
  statement even if it is the same transfer.
- Matching uses the transaction code only, not the amount. Statement
  amounts may be net of a bank commission.
- Appending Transfers files does not add their rows until you click
  **Scan**. Removing files updates the table immediately.
