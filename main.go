package main

import (
	"path/filepath"

	"fyne.io/fyne/v2/app"
)

func main() {
	a := app.NewWithID(appID)
	root := a.Storage().RootURI()
	dir := root.Path()
	if dir == "" {
		dir = "."
	}
	if len(dir) >= 3 && dir[0] == '/' && dir[2] == ':' {
		dir = dir[1:]
	}
	dir = filepath.Clean(dir)
	cfgPath := ConfigPath(dir)
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		cfg = DefaultConfig()
	}
	ui := newUI(a, dir, cfgPath, cfg)
	if err != nil {
		ui.appendLog("config load failed: " + err.Error())
	} else {
		ui.appendLog("config: " + cfgPath)
	}
	ui.show()
}
