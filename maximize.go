package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"github.com/go-gl/glfw/v3.4/glfw"
)

func maximizeWindow(w fyne.Window) {
	if nw, ok := w.(driver.NativeWindow); ok {
		maximized := false
		nw.RunNative(func(ctx any) {
			if maximizeNative(ctx) {
				maximized = true
				return
			}
			if win := glfw.GetCurrentContext(); win != nil {
				win.Maximize()
				maximized = true
			}
		})
		if maximized {
			return
		}
	}
	w.Resize(fyne.NewSize(1600, 900))
}
