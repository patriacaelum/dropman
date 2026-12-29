package main

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const sidebarWidth float32 = 72

type uiApp struct {
	app        fyne.App
	win        fyne.Window
	storageDir string
	cfgPath    string
	cfg        Config
	mgr        *Manager
	ctx        context.Context

	stories         []Story
	selected        string
	loading         bool
	expanding       bool
	charIndex       int
	models          []string
	modelsAttempted bool

	settingsBubble *bubble

	status *widget.Label
	ip     *widget.Label
	cost   *widget.Label
	log    *widget.Entry

	createBtn   *widget.Button
	destroyBtn  *widget.Button
	webBtn      *widget.Button
	refreshBtn  *widget.Button
	settingsBtn *widget.Button

	sidebar      *fyne.Container
	storyList    *fyne.Container
	main         *fyne.Container
	settingsPane fyne.CanvasObject
	storyPane    fyne.CanvasObject

	storyTitle    *widget.Label
	prompt        *widget.Entry
	charList      *widget.List
	charFolder    *widget.Label
	draftPath     *widget.Label
	expandBtn     *widget.Button
	preview       *widget.Entry
	modelSelect   *widget.Select
	tempSlider    *widget.Slider
	tempLabel     *widget.Label
	storySettings *widget.Accordion
}

func newUI(a fyne.App, storageDir, cfgPath string, cfg Config) *uiApp {
	u := &uiApp{
		app:        a,
		win:        a.NewWindow("dropman"),
		storageDir: storageDir,
		cfgPath:    cfgPath,
		cfg:        cfg,
		ctx:        context.Background(),
		selected:   selectionSettings,
		charIndex:  -1,
	}
	stories, err := ListStories(storageDir)
	if err != nil {
		stories = []Story{}
	}
	u.stories = stories
	u.selected = NormalizeSelection(cfg.LastSelection, stories)
	u.build()
	u.mgr = NewManager(cfg, Callbacks{
		OnState:    u.applyState,
		OnLog:      u.appendLog,
		OnNotify:   u.notify,
		OnIdleWarn: u.idleWarn,
	})
	u.applyState(u.mgr.Snapshot())
	u.mgr.Start(u.ctx)
	u.showSelection(u.selected)
	u.persistSelection()
	if err != nil {
		u.appendLog("story list failed: " + err.Error())
	}
	return u
}

func (u *uiApp) build() {
	u.buildSettingsWidgets()
	u.settingsPane = u.buildSettingsPane()
	u.storyPane = u.buildStoryPane()
	u.sidebar = u.buildSidebar()
	u.main = container.NewStack(u.settingsPane)
	u.win.SetContent(container.NewBorder(nil, nil, u.sidebar, nil, u.main))
	u.win.Resize(fyne.NewSize(1100, 720))
}

func (u *uiApp) buildSettingsWidgets() {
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
}

func (u *uiApp) buildSettingsPane() fyne.CanvasObject {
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
	return container.NewBorder(top, nil, nil, nil, container.NewScroll(u.log))
}

func (u *uiApp) buildSidebar() *fyne.Container {
	u.settingsBubble = newBubble("⚙", u.selected == selectionSettings, func() {
		u.selectSettings()
	}, nil)
	plus := newBubble("+", false, u.onCreateStory, nil)
	u.storyList = container.NewVBox()
	u.refreshSidebar()
	scroll := container.NewVScroll(u.storyList)
	col := container.NewBorder(u.settingsBubble, plus, nil, nil, scroll)
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameOverlayBackground))
	bg.SetMinSize(fyne.NewSize(sidebarWidth, 1))
	return container.NewStack(bg, container.NewPadded(col))
}

func (u *uiApp) refreshSidebar() {
	if u.storyList == nil {
		return
	}
	u.storyList.Objects = nil
	for _, story := range u.stories {
		s := story
		btn := newBubble(BubbleLabel(s), u.selected == s.ID, func() {
			u.selectStory(s.ID)
		}, func(ev *fyne.PointEvent) {
			u.storyBubbleMenu(s.ID, ev)
		})
		u.storyList.Add(btn)
	}
	u.storyList.Refresh()
	if u.settingsBubble != nil {
		u.settingsBubble.selected = u.selected == selectionSettings
		u.settingsBubble.Refresh()
	}
	if u.sidebar != nil {
		u.sidebar.Refresh()
	}
}

func (u *uiApp) selectSettings() {
	u.autosaveCurrentStory()
	u.showSelection(selectionSettings)
	u.persistSelection()
}

func (u *uiApp) selectStory(id string) {
	u.autosaveCurrentStory()
	u.showSelection(id)
	u.persistSelection()
}

func (u *uiApp) showSelection(sel string) {
	sel = NormalizeSelection(sel, u.stories)
	u.selected = sel
	u.refreshSidebar()
	if sel == selectionSettings {
		u.main.Objects = []fyne.CanvasObject{u.settingsPane}
		u.main.Refresh()
		return
	}
	story, i := FindStory(u.stories, sel)
	if i < 0 {
		u.showSelection(selectionSettings)
		return
	}
	u.loadStoryWidgets(story)
	u.main.Objects = []fyne.CanvasObject{u.storyPane}
	u.main.Refresh()
	u.refreshModelsIfReady()
}

func (u *uiApp) persistSelection() {
	u.cfg.LastSelection = u.selected
	if err := SaveConfig(u.cfgPath, u.cfg); err != nil {
		u.appendLog("save selection failed: " + err.Error())
	}
}

func (u *uiApp) currentStory() (Story, int) {
	if u.selected == selectionSettings {
		return Story{}, -1
	}
	return FindStory(u.stories, u.selected)
}

func (u *uiApp) autosaveCurrentStory() {
	if u.loading {
		return
	}
	story, i := u.currentStory()
	if i < 0 {
		return
	}
	u.collectStoryFromWidgets(&story)
	u.stories[i] = story
	if err := SaveStory(StoryPath(u.storageDir, story.ID), story); err != nil {
		u.appendLog("story save failed: " + err.Error())
	}
}

func (u *uiApp) replaceStory(story Story) {
	_, i := FindStory(u.stories, story.ID)
	if i < 0 {
		u.stories = append(u.stories, story)
	} else {
		u.stories[i] = story
	}
	if err := SaveStory(StoryPath(u.storageDir, story.ID), story); err != nil {
		u.appendLog("story save failed: " + err.Error())
	}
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
		if st.HTTPSReady && u.selected != selectionSettings && !u.modelsAttempted {
			u.refreshModelsIfReady()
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
			regions, size, err := catalogRegionsForSlug(u.ctx, sizes, u.cfg.Size)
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
	var token *focusEntry
	var size *focusEntry
	region := widget.NewSelect([]string{}, nil)
	if u.cfg.Region != "" {
		region.Options = []string{u.cfg.Region}
		region.SetSelected(u.cfg.Region)
	}

	lastToken := strings.TrimSpace(u.cfg.APIToken)
	lastSize := strings.TrimSpace(u.cfg.Size)
	loadRegions := func() {
		tok := ""
		sizeSlug := lastSize
		if token != nil {
			tok = strings.TrimSpace(token.Text)
		}
		if size != nil {
			sizeSlug = strings.TrimSpace(size.Text)
		}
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
			regions, _, err := catalogRegionsForSlug(u.ctx, sizes, sizeSlug)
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
	}

	token = newFocusPasswordEntry(func() {
		cur := strings.TrimSpace(token.Text)
		if cur == lastToken {
			return
		}
		lastToken = cur
		loadRegions()
	})
	if u.cfg.APIToken != "" {
		token.SetText(u.cfg.APIToken)
	}
	size = newFocusEntry(func() {
		cur := strings.TrimSpace(size.Text)
		if cur == lastSize {
			return
		}
		lastSize = cur
		loadRegions()
	})
	size.SetText(u.cfg.Size)

	name := widget.NewEntry()
	name.SetText(u.cfg.DropletName)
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
	if u.cfg.AdminPassword != "" {
		pass.SetText(u.cfg.AdminPassword)
	}
	idle := widget.NewEntry()
	idle.SetText(fmt.Sprintf("%d", u.cfg.IdleMinutes))
	userData := widget.NewMultiLineEntry()
	userData.SetText(u.cfg.UserDataTemplate)
	userData.Wrapping = fyne.TextWrapOff
	userData.SetMinRowsVisible(6)

	form := container.New(layout.NewFormLayout(),
		settingsLabel("API token", SettingsTooltip(settingAPIToken), u.win), token,
		settingsLabel("Region", SettingsTooltip(settingRegion), u.win), region,
		settingsLabel("Droplet name", SettingsTooltip(settingDropletName), u.win), name,
		settingsLabel("Size slug", SettingsTooltip(settingSize), u.win), size,
		settingsLabel("Image / snapshot ID", SettingsTooltip(settingImage), u.win), image,
		settingsLabel("SSH fingerprint", SettingsTooltip(settingSSH), u.win), ssh,
		settingsLabel("Volume ID", SettingsTooltip(settingVolumeID), u.win), volID,
		settingsLabel("Volume size GB", SettingsTooltip(settingVolumeSize), u.win), volSize,
		settingsLabel("Admin email", SettingsTooltip(settingAdminEmail), u.win), email,
		settingsLabel("Admin password", SettingsTooltip(settingAdminPassword), u.win), pass,
		settingsLabel("Idle minutes", SettingsTooltip(settingIdleMinutes), u.win), idle,
		settingsLabel("Cloud-init", SettingsTooltip(settingCloudInit), u.win), userData,
	)

	content := container.NewVScroll(form)
	d := dialog.NewCustomConfirm("Settings", "Save", "Cancel", content, func(save bool) {
		if !save {
			return
		}
		next := u.cfg
		next.APIToken = strings.TrimSpace(token.Text)
		next.Region = strings.TrimSpace(region.Selected)
		next.DropletName = strings.TrimSpace(name.Text)
		next.Size = strings.TrimSpace(size.Text)
		next.Image = strings.TrimSpace(image.Text)
		next.SSHFingerprint = strings.TrimSpace(ssh.Text)
		next.VolumeID = strings.TrimSpace(volID.Text)
		next.AdminEmail = strings.TrimSpace(email.Text)
		next.AdminPassword = pass.Text
		next.UserDataTemplate = userData.Text
		next.LastSelection = u.selected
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
		u.refreshModelsIfReady()
	}, u.win)
	d.Resize(fyne.NewSize(680, 560))
	d.Show()

	if strings.TrimSpace(u.cfg.APIToken) != "" || strings.TrimSpace(token.Text) != "" {
		loadRegions()
	}
}

func fyneURIPath(uri fyne.URI) string {
	if uri == nil {
		return ""
	}
	p := uri.Path()
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.Clean(p)
}

func (u *uiApp) show() {
	u.win.CenterOnScreen()
	u.app.Lifecycle().SetOnStarted(func() {
		maximizeWindow(u.win)
	})
	u.win.ShowAndRun()
}

type bubble struct {
	widget.BaseWidget
	label    string
	selected bool
	onTap    func()
	onSecond func(*fyne.PointEvent)
}

func newBubble(label string, selected bool, onTap func(), onSecond func(*fyne.PointEvent)) *bubble {
	b := &bubble{label: label, selected: selected, onTap: onTap, onSecond: onSecond}
	b.ExtendBaseWidget(b)
	return b
}

func (b *bubble) Tapped(*fyne.PointEvent) {
	if b.onTap != nil {
		b.onTap()
	}
}

func (b *bubble) TappedSecondary(ev *fyne.PointEvent) {
	if b.onSecond != nil {
		b.onSecond(ev)
	}
}

func (b *bubble) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameButton))
	bg.CornerRadius = 10
	text := canvas.NewText(b.label, theme.Color(theme.ColorNameForeground))
	text.Alignment = fyne.TextAlignCenter
	text.TextSize = 16
	r := &bubbleRenderer{bubble: b, bg: bg, text: text}
	r.Refresh()
	return r
}

type bubbleRenderer struct {
	bubble *bubble
	bg     *canvas.Rectangle
	text   *canvas.Text
}

func (r *bubbleRenderer) Destroy() {}

func (r *bubbleRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	textSize := r.text.MinSize()
	r.text.Resize(textSize)
	r.text.Move(fyne.NewPos(
		(size.Width-textSize.Width)/2,
		(size.Height-textSize.Height)/2,
	))
}

func (r *bubbleRenderer) MinSize() fyne.Size {
	return fyne.NewSize(56, 56)
}

func (r *bubbleRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.text}
}

func (r *bubbleRenderer) Refresh() {
	if r.bubble.selected {
		r.bg.FillColor = theme.Color(theme.ColorNamePrimary)
		r.text.Color = theme.Color(theme.ColorNameForegroundOnPrimary)
	} else {
		r.bg.FillColor = theme.Color(theme.ColorNameButton)
		r.text.Color = theme.Color(theme.ColorNameForeground)
	}
	r.text.Text = r.bubble.label
	r.bg.Refresh()
	r.text.Refresh()
}
