package main

import (
	"fyne.io/fyne/v2/app"
)

func main() {
	a := app.NewWithID(appID)
	root := a.Storage().RootURI()
	dir := root.Path()
	if dir == "" {
		dir = "."
	}
	cfgPath := ConfigPath(dir)
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		cfg = DefaultConfig()
	}
	ui := newUI(a, cfgPath, cfg)
	if err != nil {
		ui.appendLog("config load failed: " + err.Error())
	} else {
		ui.appendLog("config: " + cfgPath)
	}
	ui.show()
}
