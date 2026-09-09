// Package ui builds the Fyne desktop interface: pick PDFs, run the scan
// pipeline, show results in a table, and export them.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/jolmedo/billing-reader/internal/export"
	"github.com/jolmedo/billing-reader/internal/match"
	"github.com/jolmedo/billing-reader/internal/model"
	"github.com/jolmedo/billing-reader/internal/ocr"
	"github.com/jolmedo/billing-reader/internal/scan"
	"github.com/jolmedo/billing-reader/internal/statement"
)

const (
	exportCategoryMatched      = "Matched (in both files)"
	exportCategoryTransferOnly = "Transfers only (not in Estado de Cuenta)"
)

// Run builds and shows the main application window, blocking until it is
// closed.
func Run() {
	a := app.NewWithID("com.jolmedo.billingreader")
	if runtime.GOOS == "windows" {
		a.Settings().SetTheme(theme.DarkTheme())
	}
	w := a.NewWindow("Billing Reader")
	w.Resize(fyne.NewSize(1400, 700))

	state := &appState{window: w}
	w.SetContent(state.buildUI())
	w.ShowAndRun()
}

// displayRow is one row shown in the results table: a Transfer, colored/bold
// if it was matched in the Estado de Cuenta file.
type displayRow struct {
	values     []string
	sourcePath string // full path; the Source PDF column shows only the basename
	matched    bool
}

type appState struct {
	window fyne.Window

	transfers        []model.Transfer
	statementEntries []model.StatementEntry
	matchResult      match.Result
	displayRows      []displayRow

	selectedPDF       []string
	transferCache     map[string][]model.Transfer // full path -> rows from that PDF
	selectedStatement string
	statementInfo     model.StatementInfo
	statementLoadID   int
	lastTransfersDir  string
	lastScanPDFs      []string
	lastScanStatement string

	statusLabel    *widget.Label
	summaryLabel   *widget.Label
	progress       *widget.ProgressBar
	table          *tipTable
	exportCategory *widget.Select
	exportCSV      *widget.Button
	exportXLSX     *widget.Button
	scanButton     *widget.Button
}

func (s *appState) buildUI() fyne.CanvasObject {
	s.statusLabel = widget.NewLabel("No PDFs selected.")
	s.statusLabel.Wrapping = fyne.TextWrapOff
	s.progress = widget.NewProgressBar()
	s.progress.Hide()

	pickButton := widget.NewButton("Add Transfers PDF...", s.onPickPDFs)
	pickFolderButton := widget.NewButton("Add Folder...", s.onPickFolder)
	manageButton := widget.NewButton("Manage Transfers...", s.onManageTransfers)
	pickStatementButton := widget.NewButton("Add/Replace Estado de Cuenta...", s.onPickStatement)
	discardStatementButton := widget.NewButton("Discard Estado de Cuenta", s.onClearStatementSelection)

	s.scanButton = widget.NewButton("Scan", s.onScan)
	s.scanButton.Disable()

	s.exportCategory = widget.NewSelect(
		[]string{exportCategoryMatched, exportCategoryTransferOnly},
		nil,
	)
	s.exportCategory.SetSelected(exportCategoryMatched)
	s.exportCSV = widget.NewButton("Export CSV...", s.onExportCSV)
	s.exportCSV.Disable()
	s.exportXLSX = widget.NewButton("Export XLSX...", s.onExportXLSX)
	s.exportXLSX.Disable()

	s.table = newTipTable(s)

	s.summaryLabel = widget.NewLabel("")
	s.summaryLabel.Wrapping = fyne.TextWrapWord
	s.summaryLabel.Alignment = fyne.TextAlignLeading
	s.updateSummaryLabel()

	pickBar := container.NewHBox(pickButton, pickFolderButton, manageButton, pickStatementButton, discardStatementButton, s.scanButton)
	actionRow := container.NewBorder(nil, nil, container.NewVBox(pickBar), nil, s.summaryLabel)
	exportBar := container.NewHBox(widget.NewLabel("Export:"), s.exportCategory, s.exportCSV, s.exportXLSX)
	statusBar := container.NewVBox(s.statusLabel, s.progress)

	return container.NewBorder(
		container.NewVBox(actionRow, exportBar, statusBar),
		nil, nil, nil,
		s.table,
	)
}

func (s *appState) onPickPDFs() {
	d := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil || reader == nil {
			return
		}
		defer reader.Close()
		path := reader.URI().Path()
		if path == "" {
			return
		}
		s.lastTransfersDir = filepath.Dir(path)
		s.addTransfersPDFs([]string{path})
	}, s.window)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".pdf"}))
	if loc := listableDir(s.lastTransfersDir); loc != nil {
		d.SetLocation(loc)
	}
	d.Show()
	d.Resize(fyne.NewSize(800, 600))
}

func (s *appState) onPickFolder() {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil || uri == nil {
			return
		}
		folderPath := uri.Path()
		if folderPath == "" {
			return
		}
		s.lastTransfersDir = folderPath

		// Find all PDF files in the selected folder (non-recursive)
		pdfs, err := s.findPDFsInFolder(folderPath)
		if err != nil {
			dialog.ShowError(fmt.Errorf("scanning folder: %w", err), s.window)
			return
		}
		if len(pdfs) == 0 {
			dialog.ShowInformation("No PDFs found", fmt.Sprintf("No PDF files found in %s", filepath.Base(folderPath)), s.window)
			return
		}

		s.addTransfersPDFs(pdfs)
	}, s.window)
	if loc := listableDir(s.lastTransfersDir); loc != nil {
		d.SetLocation(loc)
	}
	d.Show()
	d.Resize(fyne.NewSize(800, 600))
}

func (s *appState) findPDFsInFolder(folderPath string) ([]string, error) {
	entries, err := os.ReadDir(folderPath)
	if err != nil {
		return nil, err
	}

	var pdfs []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(strings.ToLower(name), ".pdf") {
			pdfs = append(pdfs, filepath.Join(folderPath, name))
		}
	}

	// Sort alphabetically for consistent ordering
	sort.Strings(pdfs)
	return pdfs, nil
}

func (s *appState) addTransfersPDFs(paths []string) {
	var fresh []string
	for _, path := range paths {
		if path == "" {
			continue
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		if containsPath(fresh, path) {
			continue
		}
		if containsPath(s.selectedPDF, path) {
			continue
		}
		fresh = append(fresh, path)
	}
	if len(fresh) == 0 {
		dialog.ShowInformation("Already selected", "Those PDF(s) are already in the Transfers list.", s.window)
		return
	}

	if len(s.selectedPDF) == 0 {
		s.selectedPDF = append([]string(nil), fresh...)
		s.updateSelectionStatus()
		return
	}

	msg := widget.NewLabel(fmt.Sprintf(
		"You already have %d Transfers PDF(s) selected.\n\nAppend the %d newly chosen file(s), or replace the current list with only those files?",
		len(s.selectedPDF), len(fresh),
	))
	msg.Wrapping = fyne.TextWrapWord

	d := dialog.NewCustom("Add Transfers PDF", "Cancel", msg, s.window)
	appendBtn := widget.NewButton("Append", func() {
		s.selectedPDF = append(s.selectedPDF, fresh...)
		s.updateSelectionStatus()
		d.Hide()
	})
	replaceBtn := widget.NewButton("Replace all", func() {
		s.selectedPDF = append([]string(nil), fresh...)
		s.pruneTransferCache()
		s.refreshResultsFromCache()
		s.updateSelectionStatus()
		d.Hide()
	})
	d.SetButtons([]fyne.CanvasObject{appendBtn, replaceBtn, widget.NewButton("Cancel", func() { d.Hide() })})
	d.Resize(fyne.NewSize(560, 240))
	d.Show()
}

func (s *appState) onManageTransfers() {
	if len(s.selectedPDF) == 0 {
		dialog.ShowInformation("No Transfers PDFs", "There are no Transfers files to manage.", s.window)
		return
	}

	checks := make([]*widget.Check, len(s.selectedPDF))
	items := make([]fyne.CanvasObject, len(s.selectedPDF))
	for i, path := range s.selectedPDF {
		checks[i] = widget.NewCheck(filepath.Base(path), nil)
		items[i] = checks[i]
	}

	list := container.NewVBox(items...)
	scroll := container.NewVScroll(list)
	scroll.SetMinSize(fyne.NewSize(440, 220))
	hint := widget.NewLabel("Check only the files you want to remove, then Remove selected. Or remove everything at once.")
	hint.Wrapping = fyne.TextWrapWord

	content := container.NewBorder(hint, nil, nil, nil, scroll)
	d := dialog.NewCustom("Manage Transfers", "Close", content, s.window)

	removeSelected := widget.NewButton("Remove selected", func() {
		kept := make([]string, 0, len(s.selectedPDF))
		for i, path := range s.selectedPDF {
			if !checks[i].Checked {
				kept = append(kept, path)
			}
		}
		if len(kept) == len(s.selectedPDF) {
			dialog.ShowInformation("Nothing selected", "Check at least one Transfers file to remove.", s.window)
			return
		}
		s.selectedPDF = kept
		s.pruneTransferCache()
		s.refreshResultsFromCache()
		s.setResultStatus()
		d.Hide()
	})
	removeAll := widget.NewButton("Remove all", func() {
		s.selectedPDF = nil
		s.pruneTransferCache()
		s.refreshResultsFromCache()
		s.updateSelectionStatus()
		d.Hide()
	})
	d.SetButtons([]fyne.CanvasObject{
		removeSelected,
		removeAll,
		widget.NewButton("Close", func() { d.Hide() }),
	})
	d.Resize(fyne.NewSize(480, 320))
	d.Show()
}

func (s *appState) onPickStatement() {
	d := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil || reader == nil {
			return
		}
		defer reader.Close()
		path := reader.URI().Path()
		if path == "" {
			return
		}
		if s.selectedStatement == "" {
			s.setStatement(path)
			return
		}
		if s.selectedStatement == path {
			dialog.ShowInformation("Already selected", filepath.Base(path)+" is already the Estado de Cuenta file.", s.window)
			return
		}
		dialog.ShowConfirm(
			"Replace Estado de Cuenta",
			fmt.Sprintf("Replace %s with %s?\nOnly one Estado de Cuenta file can be used at a time.",
				filepath.Base(s.selectedStatement), filepath.Base(path)),
			func(ok bool) {
				if !ok {
					return
				}
				s.setStatement(path)
			},
			s.window,
		)
	}, s.window)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".pdf"}))
	d.Show()
	d.Resize(fyne.NewSize(800, 600))
}

func (s *appState) onClearStatementSelection() {
	if s.selectedStatement == "" {
		dialog.ShowInformation("No Estado de Cuenta", "There is no Estado de Cuenta file to discard.", s.window)
		return
	}
	s.clearStatement()
}

func (s *appState) setStatement(path string) {
	s.selectedStatement = path
	s.updateSelectionStatus()
	s.loadStatementInfo(path)
}

func (s *appState) clearStatement() {
	s.statementLoadID++
	s.selectedStatement = ""
	s.statementInfo = model.StatementInfo{}
	s.updateSummaryLabel()
	s.updateSelectionStatus()
}

func (s *appState) loadStatementInfo(path string) {
	s.statementLoadID++
	id := s.statementLoadID
	s.summaryLabel.SetText("Reading Estado de Cuenta header...")

	go func() {
		info, err := statement.ExtractInfo(path)
		fyne.Do(func() {
			if id != s.statementLoadID || s.selectedStatement != path {
				return
			}
			if err != nil {
				s.statementInfo = model.StatementInfo{}
				s.summaryLabel.SetText("Could not read Estado de Cuenta header: " + err.Error())
				return
			}
			s.statementInfo = info
			s.updateSummaryLabel()
		})
	}()
}

func (s *appState) updateSummaryLabel() {
	if s.summaryLabel == nil {
		return
	}
	if s.selectedStatement == "" {
		s.summaryLabel.SetText("No Estado de Cuenta loaded.")
		return
	}
	if s.statementInfo.Empty() {
		s.summaryLabel.SetText("Could not read header/footer from " + filepath.Base(s.selectedStatement) + ".")
		return
	}
	s.summaryLabel.SetText(s.statementInfo.Display())
}

func (s *appState) updateSelectionStatus() {
	s.updateScanButton()
	parts := make([]string, 0, 2)
	if n := len(s.selectedPDF); n > 0 {
		parts = append(parts, fmt.Sprintf("%d transfer PDF(s) selected", n))
	}
	if s.selectedStatement != "" {
		parts = append(parts, "Estado de Cuenta: "+filepath.Base(s.selectedStatement))
	}
	if len(parts) == 0 {
		s.statusLabel.SetText("No PDFs selected.")
		return
	}
	switch {
	case len(s.selectedPDF) == 0:
		s.statusLabel.SetText(strings.Join(parts, " | ") + ". Add at least one Transfers PDF, then click Scan.")
	case s.selectedStatement == "":
		s.statusLabel.SetText(strings.Join(parts, " | ") + ". Add an Estado de Cuenta file, then click Scan.")
	default:
		s.statusLabel.SetText(strings.Join(parts, " | ") + ". Click Scan to process.")
	}
}

func (s *appState) updateScanButton() {
	if s.scanButton == nil {
		return
	}
	if len(s.selectedPDF) > 0 && s.selectedStatement != "" {
		s.scanButton.Enable()
		return
	}
	s.scanButton.Disable()
}

func (s *appState) alreadyScannedCurrentSelection() bool {
	if s.lastScanStatement == "" || s.selectedStatement == "" {
		return false
	}
	if s.selectedStatement != s.lastScanStatement {
		return false
	}
	if len(s.selectedPDF) != len(s.lastScanPDFs) {
		return false
	}
	for i, p := range s.selectedPDF {
		if p != s.lastScanPDFs[i] {
			return false
		}
	}
	return true
}

func containsPath(paths []string, path string) bool {
	for _, p := range paths {
		if p == path {
			return true
		}
	}
	return false
}

func (s *appState) pruneTransferCache() {
	if s.transferCache == nil {
		s.transferCache = make(map[string][]model.Transfer)
		return
	}
	keep := make(map[string]bool, len(s.selectedPDF))
	for _, p := range s.selectedPDF {
		keep[p] = true
	}
	for p := range s.transferCache {
		if !keep[p] {
			delete(s.transferCache, p)
		}
	}
}

func (s *appState) uncachedPDF() []string {
	var out []string
	for _, p := range s.selectedPDF {
		if _, ok := s.transferCache[p]; !ok {
			out = append(out, p)
		}
	}
	return out
}

func (s *appState) refreshResultsFromCache() {
	s.transfers = scan.Combine(s.selectedPDF, s.transferCache)
	s.matchResult = match.Compare(s.transfers, s.statementEntries)
	s.rebuildDisplayRows()
	s.updateExportButtons()
}

func (s *appState) storeScanResults(paths []string, found []model.Transfer) {
	if s.transferCache == nil {
		s.transferCache = make(map[string][]model.Transfer)
	}
	for _, p := range paths {
		s.transferCache[p] = []model.Transfer{}
	}
	for _, t := range found {
		s.transferCache[t.SourcePDF] = append(s.transferCache[t.SourcePDF], t)
	}
}

func listableDir(path string) fyne.ListableURI {
	if path == "" {
		return nil
	}
	u, err := storage.ListerForURI(storage.NewFileURI(path))
	if err != nil {
		return nil
	}
	return u
}

func (s *appState) onScan() {
	if len(s.selectedPDF) == 0 || s.selectedStatement == "" {
		dialog.ShowInformation("Cannot scan", "Select at least one Transfers PDF and one Estado de Cuenta file first.", s.window)
		return
	}
	if s.alreadyScannedCurrentSelection() {
		dialog.ShowInformation(
			"Nothing to do",
			"There is nothing to do: these Transfers files and this Estado de Cuenta have already been scanned and compared.",
			s.window,
		)
		return
	}

	s.pruneTransferCache()
	toScan := append([]string(nil), s.uncachedPDF()...)
	statementPath := s.selectedStatement
	scannedPDFs := append([]string(nil), s.selectedPDF...)
	scannedStmt := s.selectedStatement

	s.disableExportButtons()
	if len(toScan) > 0 {
		s.progress.Show()
		s.progress.SetValue(0)
	}

	go func() {
		var found []model.Transfer
		if len(toScan) > 0 {
			engine, err := ocr.New()
			if err != nil {
				fyne.Do(func() {
					s.progress.Hide()
					dialog.ShowError(fmt.Errorf("initializing OCR engine: %w", err), s.window)
				})
				return
			}
			var scanErr error
			found, scanErr = scan.Files(toScan, engine, func(p scan.Progress) {
				fyne.Do(func() { s.updateProgress(p) })
			})
			engine.Close()
			if scanErr != nil {
				fyne.Do(func() {
					s.progress.Hide()
					dialog.ShowError(scanErr, s.window)
				})
				return
			}
		}

		var entries []model.StatementEntry
		var info model.StatementInfo
		if statementPath != "" {
			fyne.Do(func() { s.statusLabel.SetText("Reading Estado de Cuenta file...") })
			var stmtErr error
			entries, info, stmtErr = statement.ScanFiles([]string{statementPath})
			if stmtErr != nil {
				fyne.Do(func() {
					s.progress.Hide()
					dialog.ShowError(stmtErr, s.window)
				})
				return
			}
		}

		fyne.Do(func() {
			s.progress.Hide()
			if len(toScan) > 0 {
				s.storeScanResults(toScan, found)
			}
			s.statementEntries = entries
			if statementPath != "" && statementPath == s.selectedStatement {
				s.statementInfo = info
				s.updateSummaryLabel()
			}
			s.refreshResultsFromCache()
			s.lastScanPDFs = scannedPDFs
			s.lastScanStatement = scannedStmt
			s.setResultStatus()
		})
	}()
}

func (s *appState) setResultStatus() {
	if len(s.uncachedPDF()) > 0 {
		s.updateSelectionStatus()
		return
	}
	if s.selectedStatement == "" {
		s.statusLabel.SetText(fmt.Sprintf("%d transfer(s) found. Add an Estado de Cuenta file and Scan again to highlight matches.", len(s.transfers)))
		return
	}
	s.statusLabel.SetText(fmt.Sprintf(
		"%d transfer(s) vs %d Estado de Cuenta row(s): %d matched (green), %d transfer-only.",
		len(s.transfers), len(s.statementEntries), len(s.matchResult.Matched), len(s.matchResult.TransferOnly),
	))
}

// rebuildDisplayRows lays out every transfer (in original order), colored
// if it was matched in the Estado de Cuenta file. Statement-only rows are
// never shown.
func (s *appState) rebuildDisplayRows() {
	matchedIDs := s.matchResult.MatchedIDs()

	rows := make([]displayRow, 0, len(s.transfers))
	for _, t := range s.transfers {
		rows = append(rows, displayRow{
			values:     t.Values(),
			sourcePath: t.SourcePDF,
			matched:    matchedIDs[strings.ToUpper(strings.TrimSpace(t.TransactionID))] && t.TransactionID != "",
		})
	}
	s.displayRows = rows
	if s.table != nil {
		s.table.hideBalloon()
		s.table.Refresh()
	}
}

func (s *appState) disableExportButtons() {
	s.exportCSV.Disable()
	s.exportXLSX.Disable()
}

func (s *appState) updateExportButtons() {
	if len(s.transfers) > 0 {
		s.exportCSV.Enable()
		s.exportXLSX.Enable()
		return
	}
	s.exportCSV.Disable()
	s.exportXLSX.Disable()
}

func (s *appState) updateProgress(p scan.Progress) {
	switch p.CurrentPhase {
	case "rendering":
		s.statusLabel.SetText(fmt.Sprintf("Rendering PDF %d/%d: %s...", p.PDFIndex, p.PDFCount, filepath.Base(p.PDFPath)))
		s.progress.SetValue(p.Fraction)
	case "ocr":
		s.statusLabel.SetText(fmt.Sprintf(
			"OCR on PDF %d/%d (%s), page %d/%d — %d found so far...",
			p.PDFIndex, p.PDFCount, filepath.Base(p.PDFPath), p.PageIndex, p.PageCount, p.FoundSoFar,
		))
		s.progress.SetValue(p.Fraction)
	case "done":
		s.statusLabel.SetText(fmt.Sprintf("OCR done. Found %d transfer(s).", p.FoundSoFar))
		s.progress.SetValue(1)
	}
}

func (s *appState) exportRows() []model.Transfer {
	switch s.exportCategory.Selected {
	case exportCategoryMatched:
		return s.matchResult.Matched
	case exportCategoryTransferOnly:
		return s.matchResult.TransferOnly
	}
	return nil
}

func (s *appState) onExportCSV() {
	rows := s.exportRows()
	d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil || writer == nil {
			return
		}
		path := writer.URI().Path()
		writer.Close()
		if err := export.WriteCSV(path, model.Headers(), rows); err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		dialog.ShowInformation("Exported", "Saved "+path, s.window)
	}, s.window)
	d.SetFileName(defaultExportName(s.exportCategory.Selected) + ".csv")
	d.Show()
}

func (s *appState) onExportXLSX() {
	rows := s.exportRows()
	d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil || writer == nil {
			return
		}
		path := writer.URI().Path()
		writer.Close()
		if err := export.WriteXLSX(path, model.Headers(), rows); err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		dialog.ShowInformation("Exported", "Saved "+path, s.window)
	}, s.window)
	d.SetFileName(defaultExportName(s.exportCategory.Selected) + ".xlsx")
	d.Show()
}

func defaultExportName(category string) string {
	switch category {
	case exportCategoryMatched:
		return "matched"
	case exportCategoryTransferOnly:
		return "transfers_only"
	}
	return "export"
}
