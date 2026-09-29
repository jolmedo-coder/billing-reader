// Package ui builds the Fyne desktop interface: pick PDFs, run the scan
// pipeline, show results in a table, and export them.
package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/jolmedo/billing-reader/internal/assets"
	"github.com/jolmedo/billing-reader/internal/export"
	"github.com/jolmedo/billing-reader/internal/logger"
	"github.com/jolmedo/billing-reader/internal/match"
	"github.com/jolmedo/billing-reader/internal/model"
	"github.com/jolmedo/billing-reader/internal/resources"
	"github.com/jolmedo/billing-reader/internal/scan"
	"github.com/jolmedo/billing-reader/internal/statement"
	"github.com/jolmedo/billing-reader/internal/version"
)

// Run builds and shows the main application window, blocking until it is
// closed.
func Run() {
	// Initialize logging
	logPath, err := logger.Init()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to initialize logging: %v\n", err)
	} else {
		logger.Info("Log file created", "path", logPath)
	}

	// Log system resources
	sysInfo := resources.SystemInfo()
	workerCount := resources.WorkerCount()
	logger.Info("System resources detected",
		"info", sysInfo,
		"worker_count", workerCount)

	a := app.NewWithID("com.jolmedo.billingreader")
	a.SetIcon(assets.Logo)
	if runtime.GOOS == "windows" {
		a.Settings().SetTheme(theme.DarkTheme())
	}
	w := a.NewWindow("TransferMatcher")
	w.SetIcon(assets.Logo)
	w.Resize(fyne.NewSize(1400, 700))

	state := &appState{
		window:        w,
		viewMode:      "transfers", // Default view
		transferCache: make(map[string][]model.Transfer),
	}
	w.SetContent(state.buildUI())

	// Set up menu bar
	state.setupMenu()

	w.ShowAndRun()
}

// displayRow is one row shown in the results table: a Transfer, colored/bold
// if it was matched in the Estado de Cuenta file.
type displayRow struct {
	values         []string
	sourcePath     string // full path; the Source PDF column shows only the basename
	matched        bool
	statementEntry *model.StatementEntry // for Reports view - stores full entry with Observaciones
}

type appState struct {
	window fyne.Window

	transfers        []model.Transfer
	statementEntries []model.StatementEntry
	matchResult      match.Result
	displayRows      []displayRow

	// View mode: "transfers", "debits", "large"
	viewMode string

	selectedPDF       []string
	transferCache     map[string][]model.Transfer // full path -> rows from that PDF
	selectedStatement string
	statementInfo     model.StatementInfo
	statementLoadID   int
	lastTransfersDir  string
	lastScanPDFs      []string
	lastScanStatement string
	scanUpToDate      bool // true if current files match last scan (disable scan button)

	// Scan state
	cancelScan    context.CancelFunc
	scanStartTime time.Time
	scanDuration  time.Duration
	timerTicker   *time.Ticker

	// Menu items for enable/disable control
	scanMenuItem        *fyne.MenuItem
	cancelMenuItem      *fyne.MenuItem
	exportMatchedItem   *fyne.MenuItem
	exportTransfersItem *fyne.MenuItem
	exportCSVItem       *fyne.MenuItem
	exportXLSXItem      *fyne.MenuItem
	reportDebitsItem    *fyne.MenuItem
	reportLargeItem     *fyne.MenuItem

	// Export state
	exportCategory string // "matched" or "transfers-only"

	statusLabel  *widget.Label
	summaryLabel *widget.Label
	timerLabel   *widget.Label
	progress     *widget.ProgressBar
	table        *tipTable
}

func (s *appState) buildUI() fyne.CanvasObject {
	s.statusLabel = widget.NewLabel("No transfer files selected.")
	s.statusLabel.Wrapping = fyne.TextWrapOff
	s.progress = widget.NewProgressBar()
	s.progress.Hide()

	s.table = newTipTable(s)

	s.summaryLabel = widget.NewLabel("")
	s.summaryLabel.Wrapping = fyne.TextWrapWord
	s.summaryLabel.Alignment = fyne.TextAlignTrailing
	s.updateSummaryLabel()

	s.timerLabel = widget.NewLabel("")
	s.timerLabel.Hide()

	// Estado de Cuenta info and timer box (right sidebar)
	// Add padding to prevent scrollbar overlap
	infoBox := container.NewPadded(
		container.NewVBox(s.summaryLabel, s.timerLabel),
	)

	// Status bar (top)
	statusBar := container.NewVBox(s.statusLabel, s.progress)

	// Layout: status bar on top, EC info on right, table in center
	return container.NewBorder(
		statusBar, // top
		nil,       // bottom
		nil,       // left
		infoBox,   // right (EC data sidebar)
		s.table,   // center
	)
}

// setupMenu creates the application menu bar.
func (s *appState) setupMenu() {
	// Initialize export category
	s.exportCategory = "matched"

	// File menu
	fileMenu := fyne.NewMenu("File",
		fyne.NewMenuItem("Add Transfers PDF...", s.onPickPDFs),
		fyne.NewMenuItem("Add Transfer Image...", s.onPickImage),
		fyne.NewMenuItem("Add PDFs Folder...", s.onPickPDFFolder),
		fyne.NewMenuItem("Add Images Folder...", s.onPickImageFolder),
		fyne.NewMenuItem("Manage Transfers...", s.onManageTransfers),
	)

	// Estado de Cuenta menu
	estadoMenu := fyne.NewMenu("Estado de Cuenta",
		fyne.NewMenuItem("Add/Replace...", s.onPickStatement),
		fyne.NewMenuItem("Discard", s.onClearStatementSelection),
	)

	// Scan menu
	s.scanMenuItem = fyne.NewMenuItem("Start", s.onScan)
	s.scanMenuItem.Disabled = true

	s.cancelMenuItem = fyne.NewMenuItem("Cancel", s.onCancelScan)
	s.cancelMenuItem.Disabled = true

	scanMenu := fyne.NewMenu("Scan",
		s.scanMenuItem,
		s.cancelMenuItem,
	)

	// Export menu
	s.exportMatchedItem = fyne.NewMenuItem("Matched (in both files)", func() {
		s.selectExportCategory("matched")
	})
	s.exportMatchedItem.Checked = true

	s.exportTransfersItem = fyne.NewMenuItem("Transfers-only (not in \"Estado de Cuenta\")", func() {
		s.selectExportCategory("transfers-only")
	})

	s.exportCSVItem = fyne.NewMenuItem("Export CSV...", s.onExportCSV)
	s.exportCSVItem.Disabled = true

	s.exportXLSXItem = fyne.NewMenuItem("Export XLSX...", s.onExportXLSX)
	s.exportXLSXItem.Disabled = true

	exportMenu := fyne.NewMenu("Export",
		s.exportMatchedItem,
		s.exportTransfersItem,
		fyne.NewMenuItemSeparator(),
		s.exportCSVItem,
		s.exportXLSXItem,
	)

	// Help menu
	helpMenu := fyne.NewMenu("Help",
		fyne.NewMenuItem("View Logs", s.onViewLogs),
		fyne.NewMenuItem("About", s.onAbout),
	)

	// Reports menu
	s.reportDebitsItem = fyne.NewMenuItem("Debits (Movimiento < 0)", s.onReportDebits)
	s.reportDebitsItem.Disabled = true

	s.reportLargeItem = fyne.NewMenuItem("Large Transactions (>= $15,000)", s.onReportLargeTransactions)
	s.reportLargeItem.Disabled = true

	reportsMenu := fyne.NewMenu("Reports",
		s.reportDebitsItem,
		s.reportLargeItem,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Show Transfers", s.onShowTransfers),
	)

	mainMenu := fyne.NewMainMenu(fileMenu, estadoMenu, scanMenu, exportMenu, reportsMenu, helpMenu)
	s.window.SetMainMenu(mainMenu)
}

// selectExportCategory updates the selected export category and menu checkmarks.
func (s *appState) selectExportCategory(category string) {
	s.exportCategory = category
	s.exportMatchedItem.Checked = (category == "matched")
	s.exportTransfersItem.Checked = (category == "transfers-only")
	s.window.MainMenu().Refresh()
}

// onViewLogs opens the log file in the system's default text editor or file manager.
func (s *appState) onViewLogs() {
	logPath := logger.LogPath()
	if logPath == "" {
		dialog.ShowInformation("No logs", "Log file path is not available.", s.window)
		return
	}

	// Check if log file exists
	if _, err := os.Stat(logPath); os.IsNotExist(err) {
		dialog.ShowError(fmt.Errorf("log file not found: %s", logPath), s.window)
		return
	}

	// Try to open the log file with the system's default application
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", logPath)
	case "darwin":
		cmd = exec.Command("open", logPath)
	default: // linux and others
		cmd = exec.Command("xdg-open", logPath)
	}

	// Run in background and show path regardless
	go func() {
		_ = cmd.Run()
	}()

	// Show location to user
	dialog.ShowInformation("Log File",
		fmt.Sprintf("Opening log file:\n\n%s\n\nIf it doesn't open automatically, please navigate to this location.", logPath),
		s.window)
}

// onAbout shows the About dialog with application information.
func (s *appState) onAbout() {
	content := widget.NewLabel(
		"TransferMatcher\n\n" +
			"Version: " + version.Version + "\n" +
			"Branch: " + version.GitBranch + "\n" +
			"Commit: " + version.GitCommit + "\n" +
			"Built: " + version.BuildDate + "\n\n" +
			"Author: Jorge Olmedo\n" +
			"Company: Freelance\n" +
			"Tech: Desktop Application with Golang\n" +
			"Year: 2026")
	content.Alignment = fyne.TextAlignCenter

	logo := canvas.NewImageFromResource(assets.Logo)
	logo.FillMode = canvas.ImageFillContain
	logo.SetMinSize(fyne.NewSize(180, 180))

	dialog.ShowCustom("About TransferMatcher", "Close",
		container.NewVBox(container.NewCenter(logo), content),
		s.window)
}

// showEntryDetails displays a dialog with full details for an Estado de Cuenta entry.
func (s *appState) showEntryDetails(entry model.StatementEntry) {
	// Create header section with entry details
	headerText := fmt.Sprintf(
		"═════════════════════════════════════════\n"+
			"ESTADO DE CUENTA ENTRY DETAILS\n"+
			"═════════════════════════════════════════\n\n"+
			"Referencia (Transaction ID):\n  %s\n\n"+
			"Date (from VENCTO):\n  %s\n\n"+
			"Amount:\n  %s\n\n"+
			"Source PDF:\n  %s\n\n"+
			"Page:\n  %d\n\n"+
			"─────────────────────────────────────────\n"+
			"Full Observaciones Text:",
		entry.Referencia,
		ifEmpty(entry.Date, "(not set)"),
		entry.Amount,
		entry.SourcePDF,
		entry.SourcePage,
	)

	headerLabel := widget.NewLabel(headerText)
	headerLabel.Wrapping = fyne.TextWrapWord

	// Create Observaciones label with wrapping
	obsLabel := widget.NewLabel(entry.Observaciones)
	obsLabel.Wrapping = fyne.TextWrapWord

	// Wrap Observaciones in a padded container for left indentation
	obsPadded := container.NewPadded(obsLabel)

	// Combine header and padded Observaciones
	content := container.NewVBox(headerLabel, obsPadded)

	// Make it scrollable for very long content
	scroll := container.NewVScroll(content)
	scroll.SetMinSize(fyne.NewSize(600, 400))

	dialog.ShowCustom("Entry Details", "Close", scroll, s.window)
}

// showTransferDetails displays a dialog with full details for a transfer entry.
func (s *appState) showTransferDetails(transfer model.Transfer) {
	// Determine match status
	matchStatus := "⚠️  NOT MATCHED"
	if transfer.TransactionID != "" {
		txID := strings.ToUpper(strings.TrimSpace(transfer.TransactionID))
		// Build matched IDs set
		matchedIDs := make(map[string]bool)
		for _, m := range s.matchResult.Matched {
			matchedIDs[strings.ToUpper(strings.TrimSpace(m.TransactionID))] = true
		}
		if matchedIDs[txID] {
			matchStatus = "✅ MATCHED with Estado de Cuenta"
		}
	}

	// Format page numbers
	pageEC := "(not matched)"
	if transfer.StatementPage > 0 {
		pageEC = strconv.Itoa(transfer.StatementPage)
	}

	// Format the content
	details := fmt.Sprintf(
		"═════════════════════════════════════════\n"+
			"TRANSFER DETAILS\n"+
			"═════════════════════════════════════════\n\n"+
			"Status:\n  %s\n\n"+
			"Transaction ID:\n  %s\n\n"+
			"Date:\n  %s\n\n"+
			"Phone:\n  %s\n\n"+
			"Account:\n  %s\n\n"+
			"Amount:\n  %s\n\n"+
			"Source File:\n  %s\n\n"+
			"Pages:\n  Transfer: %d | Estado de Cuenta: %s",
		matchStatus,
		ifEmpty(transfer.TransactionID, "(not extracted)"),
		transfer.Date,
		ifEmpty(transfer.Phone, "(not set)"),
		transfer.Account,
		transfer.Amount,
		transfer.SourcePDF,
		transfer.SourcePage,
		pageEC,
	)

	content := widget.NewLabel(details)
	content.Wrapping = fyne.TextWrapWord

	// Make it scrollable for very long content
	scroll := container.NewVScroll(content)
	scroll.SetMinSize(fyne.NewSize(500, 300))

	dialog.ShowCustom("Transfer Details", "Close", scroll, s.window)
}

// ifEmpty returns fallback if s is empty, otherwise returns s.
func ifEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// onCancelScan cancels the currently running scan.
func (s *appState) onCancelScan() {
	if s.cancelScan != nil {
		logger.Info("User requested scan cancellation")
		s.cancelScan()
	}
}

// startTimer starts the scan timer display.
func (s *appState) startTimer() {
	s.scanStartTime = time.Now()
	s.timerLabel.SetText("⏱️  Elapsed: 0s")
	s.timerLabel.Show()

	s.timerTicker = time.NewTicker(time.Second)
	go func() {
		for range s.timerTicker.C {
			elapsed := time.Since(s.scanStartTime)
			fyne.Do(func() {
				if s.timerLabel != nil {
					s.timerLabel.SetText(fmt.Sprintf("⏱️  Elapsed: %s", formatDuration(elapsed)))
				}
			})
		}
	}()
}

// stopTimer stops the scan timer and shows the final duration.
func (s *appState) stopTimer(cancelled bool) {
	if s.timerTicker != nil {
		s.timerTicker.Stop()
		s.timerTicker = nil
	}

	s.scanDuration = time.Since(s.scanStartTime)

	if cancelled {
		s.timerLabel.SetText(fmt.Sprintf("⚠️  Cancelled after %s", formatDuration(s.scanDuration)))
	} else {
		s.timerLabel.SetText(fmt.Sprintf("✓ Completed in %s", formatDuration(s.scanDuration)))
	}
}

// formatDuration formats a duration for display (e.g., "2m 34s").
func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	m := d / time.Minute
	s := (d % time.Minute) / time.Second
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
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

func (s *appState) onPickImage() {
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
		s.addTransfersPDFs([]string{path}) // Same function works for both PDFs and images
	}, s.window)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".jpg", ".jpeg", ".png"}))
	if loc := listableDir(s.lastTransfersDir); loc != nil {
		d.SetLocation(loc)
	}
	d.Show()
	d.Resize(fyne.NewSize(800, 600))
}

func (s *appState) onPickPDFFolder() {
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

func (s *appState) onPickImageFolder() {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil || uri == nil {
			return
		}
		folderPath := uri.Path()
		if folderPath == "" {
			return
		}
		s.lastTransfersDir = folderPath

		// Find all image files in the selected folder (non-recursive)
		images, err := s.findImagesInFolder(folderPath)
		if err != nil {
			dialog.ShowError(fmt.Errorf("scanning folder: %w", err), s.window)
			return
		}
		if len(images) == 0 {
			dialog.ShowInformation("No images found", fmt.Sprintf("No image files found in %s", filepath.Base(folderPath)), s.window)
			return
		}

		s.addTransfersPDFs(images) // Same function works for both PDFs and images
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

func (s *appState) findImagesInFolder(folderPath string) ([]string, error) {
	entries, err := os.ReadDir(folderPath)
	if err != nil {
		return nil, err
	}

	var images []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext == ".jpg" || ext == ".jpeg" || ext == ".png" {
			images = append(images, filepath.Join(folderPath, name))
		}
	}

	// Sort alphabetically for consistent ordering
	sort.Strings(images)
	return images, nil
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
		dialog.ShowInformation("Already selected", "Those file(s) are already in the Transfers list.", s.window)
		return
	}

	if len(s.selectedPDF) == 0 {
		s.selectedPDF = append([]string(nil), fresh...)
		s.scanUpToDate = false // Files changed
		s.updateSelectionStatus()
		return
	}

	msg := widget.NewLabel(fmt.Sprintf(
		"You already have %d transfer file(s) selected.\n\nAppend the %d newly chosen file(s), or replace the current list with only those files?",
		len(s.selectedPDF), len(fresh),
	))
	msg.Wrapping = fyne.TextWrapWord

	d := dialog.NewCustom("Add Transfer Files", "Cancel", msg, s.window)
	appendBtn := widget.NewButton("Append", func() {
		s.selectedPDF = append(s.selectedPDF, fresh...)
		s.scanUpToDate = false // Files changed
		s.updateSelectionStatus()
		d.Hide()
	})
	replaceBtn := widget.NewButton("Replace all", func() {
		s.selectedPDF = append([]string(nil), fresh...)
		s.scanUpToDate = false // Files changed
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
		dialog.ShowInformation("No Transfer Files", "There are no transfer files to manage.", s.window)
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
		s.scanUpToDate = false // Files changed
		s.pruneTransferCache()
		s.refreshResultsFromCache()
		s.setResultStatus()
		d.Hide()
	})
	removeAll := widget.NewButton("Remove all", func() {
		s.selectedPDF = nil
		s.scanUpToDate = false // Files changed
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
			dialog.ShowInformation("Already selected", filepath.Base(path)+" is already the \"Estado de Cuenta\" file.", s.window)
			return
		}
		dialog.ShowConfirm(
			"Replace \"Estado de Cuenta\"",
			fmt.Sprintf("Replace %s with %s?\nOnly one \"Estado de Cuenta\" file can be used at a time.",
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
		dialog.ShowInformation("No \"Estado de Cuenta\"", "There is no \"Estado de Cuenta\" file to discard.", s.window)
		return
	}
	s.clearStatement()
}

func (s *appState) setStatement(path string) {
	s.selectedStatement = path
	s.scanUpToDate = false // EC changed

	// If currently viewing a report, switch back to transfers view
	// (new EC data not loaded yet, so old report would be invalid)
	if s.viewMode == "debits" || s.viewMode == "large" {
		fyne.Do(func() {
			s.viewMode = "transfers"
			s.rebuildDisplayRows()
			s.updateTableColumnWidths()
			s.updateExportMenu()
		})
	}

	s.updateSelectionStatus()
	s.loadStatementInfo(path)
	s.loadStatementEntries(path)
}

func (s *appState) clearStatement() {
	s.statementLoadID++
	s.selectedStatement = ""
	s.statementInfo = model.StatementInfo{}
	s.statementEntries = nil

	// If currently viewing a report, switch back to transfers view and clear display
	if s.viewMode == "debits" || s.viewMode == "large" {
		fyne.Do(func() {
			s.viewMode = "transfers"
			s.rebuildDisplayRows() // Will rebuild based on transfers
			s.updateTableColumnWidths()
			s.updateExportMenu()
		})
	}

	s.updateSummaryLabel()
	s.updateSelectionStatus()
	s.updateReportButtons()
}

func (s *appState) loadStatementInfo(path string) {
	s.statementLoadID++
	id := s.statementLoadID
	s.summaryLabel.SetText("Reading \"Estado de Cuenta\" header...")

	go func() {
		info, err := statement.ExtractInfo(path)
		fyne.Do(func() {
			if id != s.statementLoadID || s.selectedStatement != path {
				return
			}
			if err != nil {
				s.statementInfo = model.StatementInfo{}
				s.summaryLabel.SetText("Could not read \"Estado de Cuenta\" header: " + err.Error())
				return
			}
			s.statementInfo = info
			s.updateSummaryLabel()
		})
	}()
}

func (s *appState) loadStatementEntries(path string) {
	// Use the current statementLoadID (already incremented by loadStatementInfo)
	id := s.statementLoadID

	go func() {
		entries, _, err := statement.ScanFiles([]string{path})
		fyne.Do(func() {
			if id != s.statementLoadID || s.selectedStatement != path {
				return
			}
			if err != nil {
				logger.Error("Failed to read Estado de Cuenta entries", "path", path, "error", err)
				s.statementEntries = nil
				s.updateReportButtons()
				return
			}
			s.statementEntries = entries
			logger.Info("Estado de Cuenta entries loaded", "path", path, "count", len(entries))
			s.updateReportButtons()
		})
	}()
}

func (s *appState) updateSummaryLabel() {
	if s.summaryLabel == nil {
		return
	}
	if s.selectedStatement == "" {
		s.summaryLabel.SetText("No \"Estado de Cuenta\" loaded.")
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
		parts = append(parts, fmt.Sprintf("%d transfer file(s) selected", n))
	}
	if s.selectedStatement != "" {
		parts = append(parts, "\"Estado de Cuenta\": "+filepath.Base(s.selectedStatement))
	}
	if len(parts) == 0 {
		s.statusLabel.SetText("No transfer files selected.")
		return
	}
	switch {
	case len(s.selectedPDF) == 0:
		s.statusLabel.SetText(strings.Join(parts, " | ") + ". Add at least one transfer file, then click Scan.")
	case s.selectedStatement == "":
		s.statusLabel.SetText(strings.Join(parts, " | ") + ". Add an \"Estado de Cuenta\" file, then click Scan.")
	default:
		s.statusLabel.SetText(strings.Join(parts, " | ") + ". Click Scan to process.")
	}
}

func (s *appState) updateScanButton() {
	if s.scanMenuItem == nil {
		return
	}
	// Enable scan only if:
	// 1. Both EC and transfers are loaded, AND
	// 2. Files have changed since last scan (scanUpToDate is false)
	if len(s.selectedPDF) > 0 && s.selectedStatement != "" && !s.scanUpToDate {
		s.scanMenuItem.Disabled = false
		return
	}
	s.scanMenuItem.Disabled = true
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
	logger.Info("refreshResultsFromCache called", "current_view", s.viewMode)

	// Switch to transfers view when refreshing results (after scan)
	shouldSwitchView := s.viewMode != "transfers"

	// Do data processing first (not UI-related)
	s.transfers = scan.Combine(s.selectedPDF, s.transferCache)
	s.matchResult = match.Compare(s.transfers, s.statementEntries)

	logger.Info("Data processing complete", "should_switch", shouldSwitchView, "transfers_count", len(s.transfers))

	// Then do all UI updates atomically on the UI thread
	if shouldSwitchView {
		logger.Info("Switching to transfers view")
		fyne.Do(func() {
			s.viewMode = "transfers"
			logger.Info("View mode set, rebuilding rows first")
			// CRITICAL: Rebuild rows FIRST so table structure updates to new column count
			s.rebuildDisplayRows()
			logger.Info("Rows rebuilt, now updating column widths")
			// NOW it's safe to set column widths for the new structure
			s.updateTableColumnWidths()
			logger.Info("Columns updated, updating buttons")
			s.updateExportButtons()
			s.updateReportButtons()
			logger.Info("Buttons updated, updating menu")
			s.updateExportMenu()
			logger.Info("View switch complete")
		})
	} else {
		logger.Info("Staying in transfers view")
		fyne.Do(func() {
			s.rebuildDisplayRows()
			s.updateExportButtons()
			s.updateReportButtons()
		})
	}

	// Mark scan as up-to-date after successful refresh
	s.scanUpToDate = true
	s.updateScanButton()

	logger.Info("refreshResultsFromCache completed")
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
		dialog.ShowInformation("Cannot scan", "Select at least one transfer file and one \"Estado de Cuenta\" file first.", s.window)
		return
	}
	if s.alreadyScannedCurrentSelection() {
		dialog.ShowInformation(
			"Nothing to do",
			"There is nothing to do: these Transfers files and this \"Estado de Cuenta\" have already been scanned and compared.",
			s.window,
		)
		return
	}

	logger.Info("Starting scan",
		"transfers_files", len(s.selectedPDF),
		"estado_file", filepath.Base(s.selectedStatement))

	s.pruneTransferCache()
	toScan := append([]string(nil), s.uncachedPDF()...)
	statementPath := s.selectedStatement
	scannedPDFs := append([]string(nil), s.selectedPDF...)
	scannedStmt := s.selectedStatement

	// Create cancellable context
	ctx, cancel := context.WithCancel(context.Background())
	s.cancelScan = cancel

	// UI state for scanning
	s.disableExportButtons()
	s.scanMenuItem.Disabled = true
	s.cancelMenuItem.Disabled = false
	s.progress.Show()
	s.progress.SetValue(0)
	s.startTimer()

	// Get worker count
	workerCount := resources.WorkerCount()

	go func() {
		var found []model.Transfer
		var scanErr error

		// Scan transfer PDFs if needed
		if len(toScan) > 0 {
			logger.Info("Scanning transfer PDFs",
				"file_count", len(toScan),
				"workers", workerCount)

			found, scanErr = scan.Files(ctx, toScan, workerCount, func(p scan.Progress) {
				fyne.Do(func() { s.updateProgress(p) })
			})

			if scanErr != nil && scanErr != context.Canceled {
				logger.Error("Scan failed", "error", scanErr)
				fyne.Do(func() {
					s.stopTimer(false)
					s.progress.Hide()
					s.updateScanButton()
					s.cancelMenuItem.Disabled = true
					s.cancelScan = nil
					dialog.ShowError(scanErr, s.window)
				})
				return
			}
		}

		cancelled := ctx.Err() == context.Canceled

		// Read Estado de Cuenta file
		var entries []model.StatementEntry
		var info model.StatementInfo
		if !cancelled && statementPath != "" {
			fyne.Do(func() { s.statusLabel.SetText("Reading \"Estado de Cuenta\" file...") })
			var stmtErr error
			entries, info, stmtErr = statement.ScanFiles([]string{statementPath})
			if stmtErr != nil {
				logger.Error("Failed to read Estado de Cuenta", "error", stmtErr)
				fyne.Do(func() {
					s.stopTimer(false)
					s.progress.Hide()
					s.updateScanButton()
					s.cancelMenuItem.Disabled = true
					s.cancelScan = nil
					dialog.ShowError(stmtErr, s.window)
				})
				return
			}
		}

		// Update UI with results
		fyne.Do(func() {
			s.stopTimer(cancelled)
			s.progress.Hide()
			s.updateScanButton()
			s.cancelMenuItem.Disabled = true
			s.cancelScan = nil

			if !cancelled {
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

				// Show summary dialog
				s.showScanSummary(len(toScan), cancelled)
			} else {
				s.statusLabel.SetText("Scan cancelled by user.")
			}
		})
	}()
}

// showScanSummary displays a post-scan summary dialog with statistics.
func (s *appState) showScanSummary(filesScanned int, cancelled bool) {
	if cancelled {
		return // Don't show summary if cancelled
	}

	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("⏱️  Duration: %s\n", formatDuration(s.scanDuration)))
	msg.WriteString(fmt.Sprintf("📄 Files processed: %d\n\n", filesScanned))
	msg.WriteString("📊 Results:\n")
	msg.WriteString(fmt.Sprintf("   • Total transfers: %d\n", len(s.transfers)))
	msg.WriteString(fmt.Sprintf("   • Matched: %d\n", len(s.matchResult.Matched)))
	msg.WriteString(fmt.Sprintf("   • Transfers-only: %d\n", len(s.matchResult.TransferOnly)))

	content := widget.NewLabel(msg.String())
	content.Wrapping = fyne.TextWrapWord

	d := dialog.NewCustom("Scan Complete", "OK", content, s.window)

	viewLogsBtn := widget.NewButton("View Logs", func() {
		d.Hide()
		s.onViewLogs()
	})

	d.SetButtons([]fyne.CanvasObject{viewLogsBtn, widget.NewButton("OK", func() { d.Hide() })})
	d.Resize(fyne.NewSize(400, 280))
	d.Show()
}

func (s *appState) setResultStatus() {
	if len(s.uncachedPDF()) > 0 {
		s.updateSelectionStatus()
		return
	}
	if s.selectedStatement == "" {
		s.statusLabel.SetText(fmt.Sprintf("%d transfer(s) found. Add an \"Estado de Cuenta\" file and Scan again to highlight matches.", len(s.transfers)))
		return
	}
	s.statusLabel.SetText(fmt.Sprintf(
		"%d transfer(s) vs %d \"Estado de Cuenta\" row(s): %d matched (green), %d transfer-only.",
		len(s.transfers), len(s.statementEntries), len(s.matchResult.Matched), len(s.matchResult.TransferOnly),
	))
}

// rebuildDisplayRows lays out every transfer (in original order), colored
// if it was matched in the Estado de Cuenta file. Statement-only rows are
// never shown.
func (s *appState) rebuildDisplayRows() {
	logger.Info("rebuildDisplayRows called", "view_mode", s.viewMode)
	switch s.viewMode {
	case "debits":
		// Show Estado de Cuenta entries with negative amounts
		rows := make([]displayRow, 0)
		for _, entry := range s.statementEntries {
			amount := parseAmount(entry.Amount)
			if amount < 0 {
				entryCopy := entry // Create a copy to get a stable pointer
				rows = append(rows, displayRow{
					values:         entry.Values(),
					sourcePath:     entry.SourcePDF,
					matched:        false, // Not applicable for EC view
					statementEntry: &entryCopy,
				})
			}
		}
		s.displayRows = rows

	case "large":
		// Show Estado de Cuenta entries with amounts >= 15000
		rows := make([]displayRow, 0)
		logger.Info("Starting large transactions filter", "threshold", 15000)

		// Debug: check first 10 entries
		debugCount := 0
		for _, entry := range s.statementEntries {
			amount := parseAmount(entry.Amount)

			// Log first 10 for debugging
			if debugCount < 10 {
				logger.Info("Checking entry",
					"referencia", entry.Referencia,
					"amount_string", entry.Amount,
					"parsed_amount", amount,
					"passes_filter", amount >= 15000)
				debugCount++
			}

			if amount >= 15000 {
				entryCopy := entry // Create a copy to get a stable pointer
				rows = append(rows, displayRow{
					values:         entry.Values(),
					sourcePath:     entry.SourcePDF,
					matched:        false,
					statementEntry: &entryCopy,
				})
			}
		}
		logger.Info("Large transactions filtered", "total_entries", len(s.statementEntries), "filtered_count", len(rows))
		s.displayRows = rows

	default: // "transfers"
		// Show transfer entries with match highlighting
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
	}

	logger.Info("Updating table after rebuild", "displayRows_count", len(s.displayRows), "table_nil", s.table == nil)
	if s.table != nil {
		s.table.hideBalloon()
		s.table.Refresh()
		logger.Info("Table refreshed successfully")
	} else {
		logger.Warn("Table is nil, skipping refresh")
	}
}

func (s *appState) disableExportButtons() {
	if s.exportCSVItem != nil {
		s.exportCSVItem.Disabled = true
	}
	if s.exportXLSXItem != nil {
		s.exportXLSXItem.Disabled = true
	}
}

func (s *appState) updateExportButtons() {
	if s.exportCSVItem == nil || s.exportXLSXItem == nil {
		return
	}
	if len(s.transfers) > 0 {
		s.exportCSVItem.Disabled = false
		s.exportXLSXItem.Disabled = false
		return
	}
	s.exportCSVItem.Disabled = true
	s.exportXLSXItem.Disabled = true
}

func (s *appState) updateReportButtons() {
	if s.reportDebitsItem == nil || s.reportLargeItem == nil {
		return
	}
	if len(s.statementEntries) > 0 {
		s.reportDebitsItem.Disabled = false
		s.reportLargeItem.Disabled = false
		return
	}
	s.reportDebitsItem.Disabled = true
	s.reportLargeItem.Disabled = true
}

func (s *appState) updateExportMenu() {
	if s.exportMatchedItem == nil || s.exportTransfersItem == nil {
		return
	}

	if s.viewMode == "debits" || s.viewMode == "large" {
		// Reports View: Hide category selection, enable export buttons if data exists
		s.exportMatchedItem.Disabled = true
		s.exportTransfersItem.Disabled = true

		// Enable export buttons if we have displayRows
		hasData := len(s.displayRows) > 0
		s.exportCSVItem.Disabled = !hasData
		s.exportXLSXItem.Disabled = !hasData
	} else {
		// Transfers View: Show category selection, use normal export logic
		s.exportMatchedItem.Disabled = false
		s.exportTransfersItem.Disabled = false

		// Enable export buttons based on transfers data
		s.updateExportButtons()
	}

	s.window.MainMenu().Refresh()
}

func (s *appState) updateProgress(p scan.Progress) {
	switch p.CurrentPhase {
	case "processing":
		inProgressText := ""
		if p.InProgressCount > 0 {
			inProgressText = fmt.Sprintf(", %d in progress", p.InProgressCount)
		}
		s.statusLabel.SetText(fmt.Sprintf(
			"Processing files: %d of %d complete%s — %d transfers found so far",
			p.CompletedCount, p.TotalCount, inProgressText, p.FoundSoFar,
		))
		s.progress.SetValue(p.Fraction)
	case "done":
		s.statusLabel.SetText(fmt.Sprintf("Scan complete. Found %d transfer(s).", p.FoundSoFar))
		s.progress.SetValue(1)
	case "cancelled":
		s.statusLabel.SetText(fmt.Sprintf("Scan cancelled. Processed %d of %d files, found %d transfer(s).",
			p.CompletedCount, p.TotalCount, p.FoundSoFar))
		s.progress.SetValue(p.Fraction)
	}
}

func (s *appState) exportRows() []model.Transfer {
	switch s.exportCategory {
	case "matched":
		return s.matchResult.Matched
	case "transfers-only":
		return s.matchResult.TransferOnly
	}
	return nil
}

func (s *appState) onExportCSV() {
	// Check if we're in report view
	if s.viewMode == "debits" || s.viewMode == "large" {
		s.exportReportCSV()
		return
	}

	// Export transfer data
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
	d.SetFileName(defaultExportName(s.exportCategory) + ".csv")
	d.Show()
}

func (s *appState) onExportXLSX() {
	// Check if we're in report view
	if s.viewMode == "debits" || s.viewMode == "large" {
		s.exportReportXLSX()
		return
	}

	// Export transfer data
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
	d.SetFileName(defaultExportName(s.exportCategory) + ".xlsx")
	d.Show()
}

func defaultExportName(category string) string {
	switch category {
	case "matched":
		return "matched"
	case "transfers-only":
		return "transfers_only"
	}
	return "export"
}

// parseAmount converts an Amount string to float64 for numeric comparison.
// Handles two formats:
// - Spanish format: "4.137.763,62" (dots as thousand separators, comma as decimal)
// - Standard format: "800.00" or "39000.00" (dot as decimal, no thousand separators or comma)
func parseAmount(amountStr string) float64 {
	// Detect format by checking for comma
	if strings.Contains(amountStr, ",") {
		// Spanish format: "4.137.763,62"
		// Remove thousand separators (dots) and replace comma with dot
		cleaned := strings.ReplaceAll(amountStr, ".", "")
		cleaned = strings.ReplaceAll(cleaned, ",", ".")
		amount, err := strconv.ParseFloat(cleaned, 64)
		if err != nil {
			return 0
		}
		return amount
	} else {
		// Standard format: "800.00" or "39000.00"
		// Just parse directly (dot is already decimal separator)
		amount, err := strconv.ParseFloat(amountStr, 64)
		if err != nil {
			return 0
		}
		return amount
	}
}

// onReportDebits switches to debits view (negative Movimiento).
func (s *appState) onReportDebits() {
	if len(s.statementEntries) == 0 {
		dialog.ShowInformation("No Data",
			"Load an \"Estado de Cuenta\" file first.", s.window)
		return
	}

	fyne.Do(func() {
		s.viewMode = "debits"
		// CRITICAL: Rebuild rows FIRST to update table structure, THEN set column widths
		s.rebuildDisplayRows()
		s.updateTableColumnWidths()
		s.updateExportMenu()
		s.statusLabel.SetText("Showing Estado de Cuenta debits (Movimiento < 0)")
	})
}

// onReportLargeTransactions switches to large transactions view (>= 15000).
func (s *appState) onReportLargeTransactions() {
	if len(s.statementEntries) == 0 {
		dialog.ShowInformation("No Data",
			"Load an \"Estado de Cuenta\" file first.", s.window)
		return
	}

	fyne.Do(func() {
		s.viewMode = "large"
		// CRITICAL: Rebuild rows FIRST to update table structure, THEN set column widths
		s.rebuildDisplayRows()
		s.updateTableColumnWidths()
		s.updateExportMenu()
		s.statusLabel.SetText("Showing Estado de Cuenta large transactions (>= $15,000)")
	})
}

// onShowTransfers switches back to transfers view.
func (s *appState) onShowTransfers() {
	fyne.Do(func() {
		s.viewMode = "transfers"
		// CRITICAL: Rebuild rows FIRST to update table structure, THEN set column widths
		s.rebuildDisplayRows()
		s.updateTableColumnWidths()
		s.updateExportMenu()
		s.setResultStatus()
	})
}

// updateTableColumnWidths updates column widths based on current view mode
func (s *appState) updateTableColumnWidths() {
	logger.Info("updateTableColumnWidths called", "view_mode", s.viewMode, "table_nil", s.table == nil)
	if s.table == nil {
		logger.Warn("Table is nil, skipping column width update")
		return
	}

	if s.viewMode == "debits" || s.viewMode == "large" {
		// Estado de Cuenta columns - match Transfers view proportions
		logger.Info("Setting EC column widths")
		s.table.SetColumnWidth(0, 200) // Referencia
		s.table.SetColumnWidth(1, 100) // Observaciones (date display)
		s.table.SetColumnWidth(2, 95)  // Amount
		s.table.SetColumnWidth(3, 220) // Source PDF (match Transfers view width)
		s.table.SetColumnWidth(4, 60)  // Page
		// Total: 675px (narrower than Transfers to prevent EC info overlap)
	} else {
		// Transfer columns
		logger.Info("Setting Transfer column widths")
		widths := model.ColumnWidths()
		for i, w := range widths {
			s.table.SetColumnWidth(i, w)
		}
	}
	logger.Info("Column widths updated successfully")
}

// exportReportCSV exports the current report view to CSV
func (s *appState) exportReportCSV() {
	entries := s.getCurrentReportEntries()
	d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil || writer == nil {
			return
		}
		path := writer.URI().Path()
		writer.Close()
		if err := export.WriteCSV(path, model.StatementHeaders(), entries); err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		dialog.ShowInformation("Exported", "Saved "+path, s.window)
	}, s.window)
	filename := "debits.csv"
	if s.viewMode == "large" {
		filename = "large_transactions.csv"
	}
	d.SetFileName(filename)
	d.Show()
}

// exportReportXLSX exports the current report view to XLSX
func (s *appState) exportReportXLSX() {
	entries := s.getCurrentReportEntries()
	d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil || writer == nil {
			return
		}
		path := writer.URI().Path()
		writer.Close()
		if err := export.WriteXLSX(path, model.StatementHeaders(), entries); err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		dialog.ShowInformation("Exported", "Saved "+path, s.window)
	}, s.window)
	filename := "debits.xlsx"
	if s.viewMode == "large" {
		filename = "large_transactions.xlsx"
	}
	d.SetFileName(filename)
	d.Show()
}

// getCurrentReportEntries returns the filtered StatementEntry list for the current report view
func (s *appState) getCurrentReportEntries() []model.StatementEntry {
	var filtered []model.StatementEntry

	if s.viewMode == "debits" {
		for _, entry := range s.statementEntries {
			if parseAmount(entry.Amount) < 0 {
				filtered = append(filtered, entry)
			}
		}
	} else if s.viewMode == "large" {
		for _, entry := range s.statementEntries {
			if parseAmount(entry.Amount) >= 15000 {
				filtered = append(filtered, entry)
			}
		}
	}

	return filtered
}
