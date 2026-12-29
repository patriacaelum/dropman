package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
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
	t.pop = widget.NewPopUp(newTooltipContent(t.text), t.win.Canvas())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(t)
	t.pop.ShowAtPosition(pos.Add(fyne.NewPos(18, 18)))
	t.pop.Resize(t.pop.MinSize())
}

func newTooltipContent(text string) fyne.CanvasObject {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	size := tooltipLabelSize(label)
	label.Resize(size)
	body := container.NewGridWrap(size, label)
	bg := canvas.NewRectangle(opaqueColor(theme.Color(theme.ColorNameOverlayBackground)))
	bg.StrokeColor = opaqueColor(theme.Color(theme.ColorNameSeparator))
	bg.StrokeWidth = 1
	bg.CornerRadius = 6
	bg.SetMinSize(size)
	return container.NewStack(bg, container.NewPadded(body))
}

// tooltipLabelSize returns the laid-out size of a wrapping label.
// Fyne wrapping labels report a tiny MinSize width, so the wrap width
// must be applied before the wrapped height is known.
func tooltipLabelSize(label *widget.Label) fyne.Size {
	plain := widget.NewLabel(label.Text)
	nat := plain.MinSize()
	width := nat.Width
	height := nat.Height
	if width > tooltipWrapWidth {
		width = tooltipWrapWidth
	}
	if width < 1 {
		width = tooltipWrapWidth
	}
	if height < 1 {
		height = 1
	}
	label.Resize(fyne.NewSize(width, height))
	label.Refresh()
	if wrapped := label.MinSize(); wrapped.Height > height {
		height = wrapped.Height
	}
	return fyne.NewSize(width, height)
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

func opaqueColor(c color.Color) color.NRGBA {
	r, g, b, _ := c.RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

func settingsLabel(text, tip string, win fyne.Window) fyne.CanvasObject {
	return container.NewHBox(widget.NewLabel(text), newInfoTip(tip, win))
}
