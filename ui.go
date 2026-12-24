package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

type uiApp struct {
	app     fyne.App
	win     fyne.Window
	cfgPath string
	cfg     Config
	mgr     *Manager
	ctx     context.Context

	status *widget.Label
	ip     *widget.Label
	cost   *widget.Label
	log    *widget.Entry

	createBtn   *widget.Button
	destroyBtn  *widget.Button
	webBtn      *widget.Button
	refreshBtn  *widget.Button
	settingsBtn *widget.Button
}

func newUI(a fyne.App, cfgPath string, cfg Config) *uiApp {
	u := &uiApp{
		app:     a,
		win:     a.NewWindow("dropman"),
		cfgPath: cfgPath,
		cfg:     cfg,
		ctx:     context.Background(),
	}
	u.build()
	u.mgr = NewManager(cfg, Callbacks{
		OnState:    u.applyState,
		OnLog:      u.appendLog,
		OnNotify:   u.notify,
		OnIdleWarn: u.idleWarn,
	})
	u.applyState(u.mgr.Snapshot())
	u.mgr.Start(u.ctx)
	return u
}

func (u *uiApp) build() {
	u.status = widget.NewLabel("No Droplet")
	u.ip = widget.NewLabel("IP: —")
	u.cost = widget.NewLabel("Cost: —")
	u.log = widget.NewMultiLineEntry()
	u.log.Wrapping = fyne.TextWrapWord
	u.log.Disable()

	u.createBtn = widget.NewButton("Create Droplet", u.onCreate)
	u.destroyBtn = widget.NewButton("Destroy Droplet", u.onDestroy)
	u.webBtn = widget.NewButton("Open WebUI", u.onOpenWeb)
	u.refreshBtn = widget.NewButton("Refresh", func() {
		go u.mgr.Refresh(u.ctx)
	})
	u.settingsBtn = widget.NewButton("Settings", u.onSettings)

	buttons := container.NewGridWithColumns(3,
		u.createBtn, u.destroyBtn, u.webBtn,
		u.refreshBtn, u.settingsBtn, widget.NewLabel(""),
	)
	top := container.NewVBox(
		widget.NewLabelWithStyle("DigitalOcean GPU Droplet", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		u.status,
		u.ip,
		u.cost,
		buttons,
	)
	u.win.SetContent(container.NewBorder(top, nil, nil, nil, container.NewScroll(u.log)))
	u.win.Resize(fyne.NewSize(640, 480))
}

func (u *uiApp) applyState(st ViewState) {
	fyne.Do(func() {
		u.status.SetText("Status: " + st.Status)
		if st.IP == "" {
			u.ip.SetText("IP: —")
		} else {
			u.ip.SetText("IP: " + st.IP)
		}
		if st.Hourly > 0 {
			u.cost.SetText(fmt.Sprintf("Cost: $%.4f/hour  session $%.4f", st.Hourly, st.SessionCost))
		} else {
			u.cost.SetText("Cost: —")
		}
		if st.Busy {
			u.createBtn.Disable()
			u.destroyBtn.Disable()
			u.refreshBtn.Disable()
		} else {
			u.refreshBtn.Enable()
			if st.HasDroplet {
				u.createBtn.Disable()
				u.destroyBtn.Enable()
			} else {
				u.createBtn.Enable()
				u.destroyBtn.Disable()
			}
		}
		if st.HTTPSReady {
			u.webBtn.Enable()
		} else {
			u.webBtn.Disable()
		}
	})
}

func (u *uiApp) appendLog(line string) {
	stamp := time.Now().Format("15:04:05")
	text := stamp + "  " + line
	fyne.Do(func() {
		cur := u.log.Text
		if cur != "" {
			cur += "\n"
		}
		u.log.SetText(cur + text)
		u.log.CursorRow = len(u.log.Text)
	})
}

func (u *uiApp) notify(title, body string) {
	u.app.SendNotification(fyne.NewNotification(title, body))
}

func (u *uiApp) idleWarn(remaining time.Duration, keep func(), destroyNow func()) {
	mins := int(remaining.Minutes())
	if mins < 1 {
		mins = 1
	}
	fyne.Do(func() {
		dialog.NewCustomConfirm(
			"Idle timeout",
			"Destroy now",
			"Keep running",
			widget.NewLabel(fmt.Sprintf("No Open WebUI activity. Destroy droplet in about %d minute(s)? Volume will be kept.", mins)),
			func(destroy bool) {
				if destroy {
					destroyNow()
					return
				}
				keep()
			},
			u.win,
		).Show()
	})
}

func (u *uiApp) onCreate() {
	if err := u.cfg.ValidateForCreate(); err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	go func() {
		price := "unknown"
		if strings.TrimSpace(u.cfg.APIToken) != "" {
			sizes, err := NewClient(u.cfg.APIToken).ListSizes(u.ctx)
			if err != nil {
				fyne.Do(func() { dialog.ShowError(err, u.win) })
				return
			}
			regions, size, err := RegionsForSize(sizes, u.cfg.Size)
			if err != nil {
				fyne.Do(func() { dialog.ShowError(err, u.win) })
				return
			}
			okRegion := false
			for _, r := range regions {
				if r == u.cfg.Region {
					okRegion = true
					break
				}
			}
			if !okRegion {
				fyne.Do(func() {
					dialog.ShowError(fmt.Errorf("size %s is not offered in region %s", u.cfg.Size, u.cfg.Region), u.win)
				})
				return
			}
			price = fmt.Sprintf("$%.4f/hour", size.PriceHourly)
		}
		fyne.Do(func() {
			dialog.ShowConfirm(
				"Create Droplet",
				fmt.Sprintf("Create %s (%s) in %s?\nHourly rate: %s\nBilling starts now.", u.cfg.DropletName, u.cfg.Size, u.cfg.Region, price),
				func(ok bool) {
					if ok {
						go u.mgr.Create(u.ctx)
					}
				},
				u.win,
			)
		})
	}()
}

func (u *uiApp) onDestroy() {
	dialog.ShowConfirm(
		"Destroy Droplet",
		fmt.Sprintf("Destroy droplet %q? GPU billing stops. The volume is kept.", u.cfg.DropletName),
		func(ok bool) {
			if ok {
				go u.mgr.Destroy(u.ctx)
			}
		},
		u.win,
	)
}

func (u *uiApp) onOpenWeb() {
	st := u.mgr.Snapshot()
	if st.IP == "" {
		return
	}
	parsed, err := url.Parse("https://" + st.IP + "/")
	if err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	if err := u.app.OpenURL(parsed); err != nil {
		dialog.ShowError(err, u.win)
	}
}

func (u *uiApp) onSettings() {
	token := widget.NewPasswordEntry()
	token.SetPlaceHolder("leave blank to keep saved token")
	region := widget.NewSelect([]string{}, nil)
	if u.cfg.Region != "" {
		region.Options = []string{u.cfg.Region}
		region.SetSelected(u.cfg.Region)
	}
	name := widget.NewEntry()
	name.SetText(u.cfg.DropletName)
	size := widget.NewEntry()
	size.SetText(u.cfg.Size)
	image := widget.NewEntry()
	image.SetText(u.cfg.Image)
	ssh := widget.NewEntry()
	ssh.SetText(u.cfg.SSHFingerprint)
	volID := widget.NewEntry()
	volID.SetText(u.cfg.VolumeID)
	volSize := widget.NewEntry()
	volSize.SetText(fmt.Sprintf("%d", u.cfg.VolumeSizeGB))
	email := widget.NewEntry()
	email.SetText(u.cfg.AdminEmail)
	pass := widget.NewPasswordEntry()
	pass.SetPlaceHolder("leave blank to keep saved password")
	idle := widget.NewEntry()
	idle.SetText(fmt.Sprintf("%d", u.cfg.IdleMinutes))
	userData := widget.NewMultiLineEntry()
	userData.SetText(u.cfg.UserDataTemplate)
	userData.Wrapping = fyne.TextWrapOff

	form := widget.NewForm(
		widget.NewFormItem("API token", token),
		widget.NewFormItem("Region", region),
		widget.NewFormItem("Droplet name", name),
		widget.NewFormItem("Size slug", size),
		widget.NewFormItem("Image / snapshot ID", image),
		widget.NewFormItem("SSH fingerprint", ssh),
		widget.NewFormItem("Volume ID", volID),
		widget.NewFormItem("Volume size GB", volSize),
		widget.NewFormItem("Admin email", email),
		widget.NewFormItem("Admin password", pass),
		widget.NewFormItem("Idle minutes", idle),
		widget.NewFormItem("Cloud-init", userData),
	)

	loadRegions := widget.NewButton("Load regions for size", func() {
		tok := strings.TrimSpace(token.Text)
		if tok == "" {
			tok = u.cfg.APIToken
		}
		if tok == "" {
			dialog.ShowError(fmt.Errorf("API token is required to load regions"), u.win)
			return
		}
		go func() {
			sizes, err := NewClient(tok).ListSizes(u.ctx)
			if err != nil {
				fyne.Do(func() { dialog.ShowError(err, u.win) })
				return
			}
			regions, _, err := RegionsForSize(sizes, strings.TrimSpace(size.Text))
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				region.Options = regions
				region.SetSelected(PreferRegion(regions, u.cfg.Region))
				region.Refresh()
			})
		}()
	})

	content := container.NewBorder(loadRegions, nil, nil, nil, container.NewVScroll(form))
	d := dialog.NewCustomConfirm("Settings", "Save", "Cancel", content, func(save bool) {
		if !save {
			return
		}
		next := u.cfg
		if strings.TrimSpace(token.Text) != "" {
			next.APIToken = strings.TrimSpace(token.Text)
		}
		next.Region = strings.TrimSpace(region.Selected)
		next.DropletName = strings.TrimSpace(name.Text)
		next.Size = strings.TrimSpace(size.Text)
		next.Image = strings.TrimSpace(image.Text)
		next.SSHFingerprint = strings.TrimSpace(ssh.Text)
		next.VolumeID = strings.TrimSpace(volID.Text)
		next.AdminEmail = strings.TrimSpace(email.Text)
		if strings.TrimSpace(pass.Text) != "" {
			next.AdminPassword = pass.Text
		}
		next.UserDataTemplate = userData.Text
		if _, err := fmt.Sscanf(strings.TrimSpace(volSize.Text), "%d", &next.VolumeSizeGB); err != nil {
			dialog.ShowError(fmt.Errorf("volume size must be a number"), u.win)
			return
		}
		if _, err := fmt.Sscanf(strings.TrimSpace(idle.Text), "%d", &next.IdleMinutes); err != nil {
			dialog.ShowError(fmt.Errorf("idle minutes must be a number"), u.win)
			return
		}
		next = next.withDefaults()
		if err := SaveConfig(u.cfgPath, next); err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		u.cfg = next
		u.mgr.SetConfig(next)
		u.appendLog("settings saved")
		go u.mgr.Refresh(u.ctx)
	}, u.win)
	d.Resize(fyne.NewSize(620, 560))
	d.Show()

	if strings.TrimSpace(u.cfg.APIToken) != "" {
		loadRegions.OnTapped()
	}
}

func (u *uiApp) show() {
	u.win.ShowAndRun()
}
