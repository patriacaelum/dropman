//go:build windows

package main

import (
	"syscall"

	"fyne.io/fyne/v2/driver"
)

func maximizeNative(ctx any) bool {
	native, ok := ctx.(driver.WindowsWindowContext)
	if !ok || native.HWND == 0 {
		return false
	}
	user32 := syscall.NewLazyDLL("user32.dll")
	showWindow := user32.NewProc("ShowWindow")
	_, _, _ = showWindow.Call(native.HWND, 3) // SW_MAXIMIZE
	return true
}
