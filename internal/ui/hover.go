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

	headers := model.Headers()
	widths := model.ColumnWidths()

	t.Length = func() (int, int) {
		return len(s.displayRows) + 1, len(headers)
	}
	t.CreateCell = func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Truncation = fyne.TextTruncateEllipsis
		return l
	}
	t.UpdateCell = func(id widget.TableCellID, obj fyne.CanvasObject) {
		label := obj.(*widget.Label)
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
	for i, w := range widths {
		t.SetColumnWidth(i, w)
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
