package main

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

func (u *uiApp) buildStoryPane() fyne.CanvasObject {
	u.storyTitle = widget.NewLabelWithStyle("Story", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	u.prompt = widget.NewMultiLineEntry()
	u.prompt.Wrapping = fyne.TextWrapWord
	u.prompt.SetPlaceHolder("System prompt")
	u.prompt.OnChanged = func(string) { u.autosaveCurrentStory() }
	u.prompt.SetMinRowsVisible(6)

	u.charIndex = -1
	u.charList = widget.NewList(
		func() int {
			story, i := u.currentStory()
			if i < 0 {
				return 0
			}
			return len(story.CharacterFiles)
		},
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			story, i := u.currentStory()
			if i < 0 || id < 0 || id >= len(story.CharacterFiles) {
				obj.(*widget.Label).SetText("")
				return
			}
			obj.(*widget.Label).SetText(story.CharacterFiles[id])
		},
	)
	u.charList.OnSelected = func(id widget.ListItemID) { u.charIndex = int(id) }
	u.charList.OnUnselected = func(id widget.ListItemID) {
		if u.charIndex == int(id) {
			u.charIndex = -1
		}
	}

	u.charFolder = widget.NewLabel("Character folder: none")
	u.draftPath = widget.NewLabel("Draft: none")
	u.preview = widget.NewMultiLineEntry()
	u.preview.Wrapping = fyne.TextWrapWord
	u.preview.SetPlaceHolder("Expansion preview")
	u.preview.SetMinRowsVisible(10)

	addChar := widget.NewButton("Add character file", u.onAddCharacter)
	removeChar := widget.NewButton("Remove link", u.onRemoveCharacter)
	setFolder := widget.NewButton("Set character folder", u.onSetCharacterFolder)
	clearFolder := widget.NewButton("Clear folder", u.onClearCharacterFolder)
	pickDraft := widget.NewButton("Choose draft", u.onPickDraft)
	u.expandBtn = widget.NewButton("Expand", u.onExpand)

	u.modelSelect = widget.NewSelect([]string{}, func(string) { u.autosaveCurrentStory() })
	u.modelSelect.PlaceHolder = "Model"
	refreshModels := widget.NewButton("Refresh", func() { go u.loadModels(true) })
	u.tempSlider = widget.NewSlider(0, 2)
	u.tempSlider.Step = 0.05
	u.tempSlider.Value = defaultTemperature
	u.tempLabel = widget.NewLabel(fmt.Sprintf("Temperature: %.2f", defaultTemperature))
	u.tempSlider.OnChanged = func(v float64) {
		u.tempLabel.SetText(fmt.Sprintf("Temperature: %.2f", v))
		u.autosaveCurrentStory()
	}

	settingsBody := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel("Model"), refreshModels, u.modelSelect),
		u.tempLabel,
		u.tempSlider,
	)
	u.storySettings = widget.NewAccordion(widget.NewAccordionItem("Story settings", settingsBody))

	charButtons := container.NewGridWithColumns(2, addChar, removeChar, setFolder, clearFolder)
	draftRow := container.NewBorder(nil, nil, pickDraft, u.expandBtn, u.draftPath)
	top := container.NewVBox(
		u.storyTitle,
		widget.NewLabel("System prompt"),
		u.prompt,
		widget.NewLabel("Characters"),
		charButtons,
		u.charFolder,
		widget.NewLabel("Draft"),
		draftRow,
	)
	chars := container.NewVScroll(u.charList)
	chars.SetMinSize(fyne.NewSize(0, 120))
	previewScroll := container.NewScroll(u.preview)
	mid := container.NewBorder(chars, u.storySettings, nil, nil, previewScroll)
	return container.NewBorder(top, nil, nil, nil, mid)
}

func (u *uiApp) loadStoryWidgets(story Story) {
	u.loading = true
	defer func() { u.loading = false }()
	u.storyTitle.SetText(story.Name)
	u.prompt.SetText(story.SystemPrompt)
	if strings.TrimSpace(story.CharacterFolder) == "" {
		u.charFolder.SetText("Character folder: none")
	} else {
		u.charFolder.SetText("Character folder: " + story.CharacterFolder + " (auto-includes .md files)")
	}
	if strings.TrimSpace(story.LastDraftPath) == "" {
		u.draftPath.SetText("Draft: none")
	} else {
		u.draftPath.SetText("Draft: " + story.LastDraftPath)
	}
	u.preview.SetText(story.LastExpansion)
	u.tempSlider.Value = story.Temperature
	u.tempSlider.Refresh()
	u.tempLabel.SetText(fmt.Sprintf("Temperature: %.2f", story.Temperature))
	u.setModelOptions(u.models, story.Model)
	u.charIndex = -1
	u.charList.UnselectAll()
	u.charList.Refresh()
	if u.expanding {
		u.expandBtn.Disable()
	} else {
		u.expandBtn.Enable()
	}
}

func (u *uiApp) collectStoryFromWidgets(story *Story) {
	story.SystemPrompt = u.prompt.Text
	story.Temperature = u.tempSlider.Value
	if u.modelSelect.Selected != "" {
		story.Model = u.modelSelect.Selected
	}
	story.LastExpansion = u.preview.Text
}

func (u *uiApp) setModelOptions(models []string, selected string) {
	opts := append([]string{}, models...)
	if selected != "" && !ModelPresent(opts, selected) {
		opts = append([]string{selected}, opts...)
	}
	u.loading = true
	u.modelSelect.Options = opts
	u.modelSelect.Refresh()
	if selected != "" {
		u.modelSelect.SetSelected(selected)
	} else {
		u.modelSelect.ClearSelected()
	}
	u.loading = false
}

func (u *uiApp) onCreateStory() {
	name := widget.NewEntry()
	name.SetPlaceHolder("Story name")
	icon := widget.NewEntry()
	icon.SetPlaceHolder("Optional emoji or short text")
	form := widget.NewForm(
		widget.NewFormItem("Name", name),
		widget.NewFormItem("Icon", icon),
	)
	d := dialog.NewCustomConfirm("New story", "Create", "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		n := strings.TrimSpace(name.Text)
		if n == "" {
			dialog.ShowError(fmt.Errorf("story name is required"), u.win)
			return
		}
		story, err := NewStory(n, icon.Text)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		u.autosaveCurrentStory()
		u.replaceStory(story)
		u.selectStory(story.ID)
	}, u.win)
	d.Resize(fyne.NewSize(520, 260))
	d.Show()
}

func (u *uiApp) storyBubbleMenu(id string, ev *fyne.PointEvent) {
	story, i := FindStory(u.stories, id)
	if i < 0 {
		return
	}
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Rename", func() { u.renameStory(story.ID) }),
		fyne.NewMenuItem("Delete", func() { u.deleteStory(story.ID) }),
	)
	pop := widget.NewPopUpMenu(menu, u.win.Canvas())
	pos := fyne.NewPos(80, 80)
	if ev != nil {
		pos = ev.AbsolutePosition
	}
	pop.ShowAtPosition(pos)
}

func (u *uiApp) renameStory(id string) {
	story, i := FindStory(u.stories, id)
	if i < 0 {
		return
	}
	entry := widget.NewEntry()
	entry.SetText(story.Name)
	icon := widget.NewEntry()
	icon.SetText(story.Icon)
	form := widget.NewForm(
		widget.NewFormItem("Name", entry),
		widget.NewFormItem("Icon", icon),
	)
	d := dialog.NewCustomConfirm("Rename story", "Save", "Cancel", form, func(ok bool) {
		if !ok {
			return
		}
		n := strings.TrimSpace(entry.Text)
		if n == "" {
			dialog.ShowError(fmt.Errorf("story name is required"), u.win)
			return
		}
		if u.selected == id {
			u.autosaveCurrentStory()
			story, i = FindStory(u.stories, id)
			if i < 0 {
				return
			}
		}
		story.Name = n
		story.Icon = strings.TrimSpace(icon.Text)
		u.replaceStory(story)
		if u.selected == id {
			u.storyTitle.SetText(story.Name)
		}
		u.refreshSidebar()
	}, u.win)
	d.Show()
}

func (u *uiApp) deleteStory(id string) {
	story, i := FindStory(u.stories, id)
	if i < 0 {
		return
	}
	dialog.ShowConfirm(
		"Delete story",
		fmt.Sprintf("Delete story %q? Vault Markdown files are kept.", story.Name),
		func(ok bool) {
			if !ok {
				return
			}
			if u.selected == id {
				u.selected = selectionSettings
			}
			if err := DeleteStory(u.storageDir, id); err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			u.stories = append(u.stories[:i], u.stories[i+1:]...)
			u.showSelection(u.selected)
			u.persistSelection()
		},
		u.win,
	)
}

func (u *uiApp) onAddCharacter() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if r == nil {
			return
		}
		path := fyneURIPath(r.URI())
		_ = r.Close()
		story, i := u.currentStory()
		if i < 0 {
			return
		}
		u.collectStoryFromWidgets(&story)
		AddCharacterLink(&story, path)
		u.replaceStory(story)
		u.charList.Refresh()
	}, u.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".md"}))
	d.Show()
}

func (u *uiApp) onRemoveCharacter() {
	story, i := u.currentStory()
	if i < 0 {
		return
	}
	if u.charIndex < 0 || u.charIndex >= len(story.CharacterFiles) {
		dialog.ShowError(fmt.Errorf("select a character link to remove"), u.win)
		return
	}
	u.collectStoryFromWidgets(&story)
	story.CharacterFiles = append(story.CharacterFiles[:u.charIndex], story.CharacterFiles[u.charIndex+1:]...)
	u.charIndex = -1
	u.replaceStory(story)
	u.charList.UnselectAll()
	u.charList.Refresh()
}

func (u *uiApp) onSetCharacterFolder() {
	dialog.NewFolderOpen(func(list fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if list == nil {
			return
		}
		story, i := u.currentStory()
		if i < 0 {
			return
		}
		u.collectStoryFromWidgets(&story)
		story.CharacterFolder = fyneURIPath(list)
		u.replaceStory(story)
		u.charFolder.SetText("Character folder: " + story.CharacterFolder + " (auto-includes .md files)")
	}, u.win).Show()
}

func (u *uiApp) onClearCharacterFolder() {
	story, i := u.currentStory()
	if i < 0 {
		return
	}
	u.collectStoryFromWidgets(&story)
	story.CharacterFolder = ""
	u.replaceStory(story)
	u.charFolder.SetText("Character folder: none")
}

func (u *uiApp) onPickDraft() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		if r == nil {
			return
		}
		path := fyneURIPath(r.URI())
		_ = r.Close()
		story, i := u.currentStory()
		if i < 0 {
			return
		}
		u.collectStoryFromWidgets(&story)
		story.LastDraftPath = path
		u.replaceStory(story)
		u.draftPath.SetText("Draft: " + path)
	}, u.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".md"}))
	d.Show()
}

func (u *uiApp) refreshModelsIfReady() {
	if u.selected == selectionSettings {
		return
	}
	st := u.mgr.Snapshot()
	if !st.HTTPSReady || st.IP == "" {
		return
	}
	if strings.TrimSpace(u.cfg.AdminEmail) == "" || strings.TrimSpace(u.cfg.AdminPassword) == "" {
		return
	}
	go u.loadModels(false)
}

func (u *uiApp) loadModels(showError bool) {
	st := u.mgr.Snapshot()
	if !st.HTTPSReady || st.IP == "" {
		if showError {
			fyne.Do(func() { dialog.ShowError(fmt.Errorf("Open WebUI HTTPS is not ready"), u.win) })
		}
		return
	}
	if strings.TrimSpace(u.cfg.AdminEmail) == "" || strings.TrimSpace(u.cfg.AdminPassword) == "" {
		if showError {
			fyne.Do(func() { dialog.ShowError(fmt.Errorf("Open WebUI admin email and password are required"), u.win) })
		}
		return
	}
	u.modelsAttempted = true
	models, err := FetchOpenWebUIModels(u.ctx, st.IP, u.cfg.AdminEmail, u.cfg.AdminPassword)
	fyne.Do(func() {
		if err != nil {
			u.modelsAttempted = false
			if showError {
				dialog.ShowError(err, u.win)
			} else {
				u.appendLog("model list failed: " + err.Error())
			}
			return
		}
		u.models = models
		story, i := u.currentStory()
		selected := ""
		if i >= 0 {
			selected = story.Model
		}
		u.setModelOptions(models, selected)
	})
}

func (u *uiApp) onExpand() {
	if u.expanding {
		return
	}
	story, i := u.currentStory()
	if i < 0 {
		return
	}
	u.collectStoryFromWidgets(&story)
	st := u.mgr.Snapshot()
	if err := ValidateExpandReady(st.HTTPSReady, st.IP, u.cfg.AdminEmail, u.cfg.AdminPassword, story.Model, story.LastDraftPath); err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	missing := MissingCharacterLinks(story)
	if len(missing) > 0 {
		dialog.ShowConfirm(
			"Missing character file",
			"These linked character files are missing:\n"+strings.Join(missing, "\n")+"\n\nRemove the links and Expand?",
			func(ok bool) {
				if !ok {
					return
				}
				RemoveCharacterLinks(&story, missing)
				u.replaceStory(story)
				u.charList.Refresh()
				u.runExpand(story, st.IP)
			},
			u.win,
		)
		return
	}
	u.runExpand(story, st.IP)
}

func (u *uiApp) runExpand(story Story, ip string) {
	u.expanding = true
	u.expandBtn.Disable()
	prevPreview := story.LastExpansion
	u.preview.SetText("")
	storyID := story.ID
	go func() {
		defer fyne.Do(func() {
			u.expanding = false
			if u.selected == storyID {
				u.expandBtn.Enable()
			}
		})
		text, saved, err := u.expandStory(story, ip)
		fyne.Do(func() {
			if err != nil {
				if u.selected == storyID {
					u.loading = true
					u.preview.SetText(prevPreview)
					u.loading = false
				}
				dialog.ShowError(err, u.win)
				u.appendLog("expand failed: " + err.Error())
				return
			}
			current, i := FindStory(u.stories, storyID)
			if i < 0 {
				u.appendLog("expanded to " + saved)
				return
			}
			if u.selected == storyID {
				u.collectStoryFromWidgets(&current)
			}
			current.LastExpansion = text
			current.LastDraftPath = story.LastDraftPath
			u.replaceStory(current)
			if u.selected == storyID {
				u.loading = true
				u.preview.SetText(text)
				u.loading = false
			}
			u.appendLog("expanded to " + saved)
		})
	}()
}

func (u *uiApp) expandStory(story Story, ip string) (string, string, error) {
	paths, err := CollectCharacterPaths(story)
	if err != nil {
		return "", "", err
	}
	docs, err := ReadCharacterDocs(paths)
	if err != nil {
		return "", "", err
	}
	draft, err := LoadDraftText(story.LastDraftPath)
	if err != nil {
		return "", "", err
	}
	base := OpenWebUIBase(ip)
	token, err := SignInOpenWebUI(u.ctx, base, u.cfg.AdminEmail, u.cfg.AdminPassword)
	if err != nil {
		return "", "", err
	}
	models, err := ListOpenWebUIModels(u.ctx, base, token)
	if err != nil {
		return "", "", err
	}
	if !ModelPresent(models, story.Model) {
		return "", "", MissingModelError(story.Model)
	}
	msgs := BuildExpandMessages(story.SystemPrompt, docs, draft)
	var streamed strings.Builder
	text, err := StreamChatCompletions(u.ctx, base, token, story.Model, story.Temperature, msgs, func(delta string) {
		streamed.WriteString(delta)
		preview := streamed.String()
		fyne.Do(func() {
			if u.selected == story.ID {
				u.loading = true
				u.preview.SetText(preview)
				u.loading = false
			}
		})
	})
	if err != nil {
		return text, "", err
	}
	if strings.TrimSpace(text) == "" {
		return "", "", fmt.Errorf("Expand returned empty text")
	}
	saved, err := SaveExpansion(story.LastDraftPath, text, time.Now())
	if err != nil {
		return text, "", err
	}
	return text, saved, nil
}
