package main

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestTooltipContentHasSpanningSize(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	text := SettingsTooltip(settingAPIToken)
	content := newTooltipContent(text)
	min := content.MinSize()
	if min.Width < 200 {
		t.Fatalf("tooltip width %v does not span wrapped text", min.Width)
	}
	if min.Width > tooltipWrapWidth+40 {
		t.Fatalf("tooltip width %v exceeds wrap width", min.Width)
	}
	if min.Height < 80 {
		t.Fatalf("tooltip height %v does not cover wrapped text", min.Height)
	}

	w := test.NewWindow(canvas.NewRectangle(nil))
	defer w.Close()
	w.Resize(fyne.NewSize(800, 600))

	pop := widget.NewPopUp(content, w.Canvas())
	pop.ShowAtPosition(fyne.NewPos(20, 20))
	pop.Resize(pop.MinSize())
	if pop.Size().Width < 200 || pop.Size().Height < 80 {
		t.Fatalf("tooltip popup too small to span text: %+v", pop.Size())
	}
}

func TestTooltipLabelSizeWrapsLongText(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	label := widget.NewLabel(SettingsTooltip(settingAPIToken))
	label.Wrapping = fyne.TextWrapWord
	size := tooltipLabelSize(label)
	if size.Width != tooltipWrapWidth {
		t.Fatalf("long tooltip width = %v, want %v", size.Width, tooltipWrapWidth)
	}
	if size.Height < 80 {
		t.Fatalf("long tooltip height = %v, want wrapped height", size.Height)
	}

	short := widget.NewLabel("Optional.")
	short.Wrapping = fyne.TextWrapWord
	shortSize := tooltipLabelSize(short)
	if shortSize.Width >= tooltipWrapWidth {
		t.Fatalf("short tooltip width = %v, should shrink to text", shortSize.Width)
	}
	if shortSize.Height < 20 {
		t.Fatalf("short tooltip height = %v", shortSize.Height)
	}
}
