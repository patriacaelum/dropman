package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const tooltipWrapWidth float32 = 360

type infoTip struct {
	widget.BaseWidget
	text string
	win  fyne.Window
	pop  *widget.PopUp
}

func newInfoTip(text string, win fyne.Window) *infoTip {
	t := &infoTip{text: text, win: win}
	t.ExtendBaseWidget(t)
	return t
}

func (t *infoTip) MouseIn(*desktop.MouseEvent) {
	if t.win == nil || t.text == "" {
		return
	}
	label := widget.NewLabel(t.text)
	label.Wrapping = fyne.TextWrapWord
	holder := container.NewGridWrap(fyne.NewSize(tooltipWrapWidth, 1), label)
	holder.Resize(fyne.NewSize(tooltipWrapWidth, label.MinSize().Height))
	t.pop = widget.NewPopUp(holder, t.win.Canvas())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(t)
	t.pop.ShowAtPosition(pos.Add(fyne.NewPos(18, 18)))
	t.pop.Resize(t.pop.MinSize())
}

func (t *infoTip) MouseMoved(*desktop.MouseEvent) {}

func (t *infoTip) MouseOut() {
	if t.pop == nil {
		return
	}
	canvas := t.win.Canvas()
	focused := canvas.Focused()
	t.pop.Hide()
	t.pop = nil
	if focused != nil {
		canvas.Focus(focused)
	}
}

func (t *infoTip) CreateRenderer() fyne.WidgetRenderer {
	icon := widget.NewIcon(theme.InfoIcon())
	return widget.NewSimpleRenderer(icon)
}

func (t *infoTip) MinSize() fyne.Size {
	return fyne.NewSquareSize(theme.IconInlineSize())
}

var _ desktop.Hoverable = (*infoTip)(nil)

type focusEntry struct {
	widget.Entry
	onFocusLost func()
}

func newFocusEntry(onFocusLost func()) *focusEntry {
	e := &focusEntry{onFocusLost: onFocusLost}
	e.Wrapping = fyne.TextWrap(fyne.TextTruncateClip)
	e.ExtendBaseWidget(e)
	return e
}

func newFocusPasswordEntry(onFocusLost func()) *focusEntry {
	e := &focusEntry{onFocusLost: onFocusLost}
	e.Password = true
	e.Wrapping = fyne.TextWrap(fyne.TextTruncateClip)
	e.ExtendBaseWidget(e)
	reveal := widget.NewButton("", nil)
	reveal.Importance = widget.LowImportance
	syncIcon := func() {
		if e.Password {
			reveal.SetIcon(theme.VisibilityIcon())
		} else {
			reveal.SetIcon(theme.VisibilityOffIcon())
		}
	}
	reveal.OnTapped = func() {
		e.Password = !e.Password
		syncIcon()
		e.Refresh()
	}
	syncIcon()
	e.ActionItem = reveal
	return e
}

func (e *focusEntry) FocusLost() {
	e.Entry.FocusLost()
	if e.onFocusLost != nil {
		e.onFocusLost()
	}
}

func settingsLabel(text, tip string, win fyne.Window) fyne.CanvasObject {
	return container.NewHBox(widget.NewLabel(text), newInfoTip(tip, win))
}
