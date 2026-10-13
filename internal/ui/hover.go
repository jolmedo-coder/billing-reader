package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/jolmedo/billing-reader/internal/model"
)

// tipTable is a Table that shows a balloon with the full Source PDF path
// when the pointer is over that column, and hides it when the pointer leaves.
type tipTable struct {
	widget.Table
	state   *appState
	pop     *widget.PopUp
	lastID  widget.TableCellID
	lastAbs fyne.Position
	shown   string
}

func newTipTable(s *appState) *tipTable {
	t := &tipTable{state: s}
	t.ExtendBaseWidget(t)

	t.Length = func() (int, int) {
		var headers []string
		if s.viewMode == "debits" || s.viewMode == "large" {
			headers = model.StatementHeaders()
		} else {
			headers = model.Headers()
		}
		return len(s.displayRows) + 1, len(headers)
	}
	t.CreateCell = func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Truncation = fyne.TextTruncateEllipsis
		return l
	}
	t.UpdateCell = func(id widget.TableCellID, obj fyne.CanvasObject) {
		label := obj.(*widget.Label)

		// Determine headers based on view mode
		var headers []string
		if s.viewMode == "debits" || s.viewMode == "large" {
			headers = model.StatementHeaders()
		} else {
			headers = model.Headers()
		}

		if id.Row == 0 {
			label.TextStyle = fyne.TextStyle{Bold: true}
			label.Importance = widget.MediumImportance
			label.SetText(headers[id.Col])
			return
		}
		row := s.displayRows[id.Row-1]
		if row.matched {
			label.TextStyle = fyne.TextStyle{Bold: true}
			label.Importance = widget.SuccessImportance
		} else {
			label.TextStyle = fyne.TextStyle{}
			label.Importance = widget.MediumImportance
		}
		label.SetText(row.values[id.Col])
	}
	t.OnHighlighted = func(id widget.TableCellID) {
		t.lastID = id
		t.syncBalloon()
	}

	// Note: In Fyne v2, columns are resizable by default.
	// SetColumnWidth provides initial sizing but columns can still be resized by the user.
	// Set initial column widths based on view mode
	if s.viewMode == "debits" || s.viewMode == "large" {
		// Estado de Cuenta columns - optimized for statement data
		t.SetColumnWidth(0, 165) // Referencia: transaction codes like "MM604WJGJFV987" (14-20 chars)
		t.SetColumnWidth(1, 95)  // VENCTO Date: "dd/mm/yyyy" (10 chars)
		t.SetColumnWidth(2, 110) // Amount: "4.137.763,62" or "39000.00" (10-12 chars)
		t.SetColumnWidth(3, 220) // Source PDF: filename (can be long)
		t.SetColumnWidth(4, 20)  // Page: page numbers
	} else {
		// Transfer columns
		widths := model.ColumnWidths()
		for i, w := range widths {
			t.SetColumnWidth(i, w)
		}
	}

	// Add click-to-view-details functionality
	t.OnSelected = func(id widget.TableCellID) {
		if id.Row == 0 {
			return // Ignore header row clicks
		}

		// Show details based on current view mode
		if s.viewMode == "debits" || s.viewMode == "large" {
			// Reports view - show Estado de Cuenta entry details
			if id.Row-1 < len(s.displayRows) && s.displayRows[id.Row-1].statementEntry != nil {
				s.showEntryDetails(*s.displayRows[id.Row-1].statementEntry)
			}
		} else {
			// Transfers view - show transfer details
			if id.Row-1 < len(s.transfers) {
				s.showTransferDetails(s.transfers[id.Row-1])
			}
		}
	}

	return t
}

func (t *tipTable) CreateRenderer() fyne.WidgetRenderer {
	r := t.Table.CreateRenderer()
	// Table.CreateRenderer rebinds the widget impl to the inner *Table;
	// point it back at the outer type so MouseIn/Moved/Out reach us.
	t.ExtendBaseWidget(t)
	return r
}

func (t *tipTable) MouseIn(ev *desktop.MouseEvent) {
	t.lastAbs = ev.AbsolutePosition
	t.Table.MouseIn(ev)
}

func (t *tipTable) MouseMoved(ev *desktop.MouseEvent) {
	t.lastAbs = ev.AbsolutePosition
	t.Table.MouseMoved(ev)
	t.syncBalloon()
}

func (t *tipTable) MouseOut() {
	t.Table.MouseOut()
	t.hideBalloon()
}

func (t *tipTable) syncBalloon() {
	id := t.lastID
	if id.Row <= 0 || id.Col != model.ColumnSourcePDF || id.Row-1 >= len(t.state.displayRows) {
		t.hideBalloon()
		return
	}
	path := t.state.displayRows[id.Row-1].sourcePath
	if path == "" {
		t.hideBalloon()
		return
	}
	pos := t.lastAbs.Add(fyne.NewPos(12, 18))
	if t.pop != nil && t.shown == path {
		t.pop.Move(pos)
		return
	}
	t.hideBalloon()
	tip := widget.NewLabel(path)
	tip.Wrapping = fyne.TextWrapOff
	t.pop = widget.NewPopUp(container.NewPadded(tip), t.state.window.Canvas())
	t.shown = path
	t.pop.ShowAtPosition(pos)
}

func (t *tipTable) hideBalloon() {
	t.shown = ""
	if t.pop != nil {
		t.pop.Hide()
		t.pop = nil
	}
}

var _ desktop.Hoverable = (*tipTable)(nil)
