package gui

import (
	"UMMC/help"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type SavesView struct {
	window       fyne.Window
	logger       *ActivityLogger
	game         string
	container    *fyne.Container
	headerText   *widget.Label
	savesList    *widget.List
	saves        []help.SaveRecord
	filtered     []help.SaveRecord
	selectedID   int
	activeInfo   *help.ActiveSaveInfo
	filterSelect *widget.Select
	activeStatus *widget.Label

	// Details widgets
	splashImage     *canvas.Image
	splashContainer *fyne.Container
	nameLabel       *widget.Label
	modLabel        *widget.Label
	statusLabel     *widget.Label
	dateLabel       *widget.Label
	pathLabel       *widget.Label
	loadBtn         *widget.Button
	copyBtn         *widget.Button
	deleteBtn       *widget.Button
}

func NewSavesView(win fyne.Window, logger *ActivityLogger, game string) *SavesView {
	sv := &SavesView{
		window:     win,
		logger:     logger,
		game:       help.NormalizeGame(game),
		selectedID: -1,
	}

	sv.buildUI()
	sv.Refresh()
	return sv
}

func (sv *SavesView) SetGame(game string) {
	sv.game = help.NormalizeGame(game)
	sv.selectedID = -1
	if sv.headerText != nil {
		sv.headerText.SetText(help.GameDisplayName(sv.game) + " Saves")
	}
	if sv.filterSelect != nil {
		sv.filterSelect.SetSelected("All Mods")
	}
	sv.Refresh()
}

func (sv *SavesView) Container() *fyne.Container {
	return sv.container
}

func (sv *SavesView) buildUI() {
	sv.savesList = widget.NewList(
		func() int {
			return len(sv.filtered)
		},
		func() fyne.CanvasObject {
			return container.NewBorder(
				nil,
				nil,
				widget.NewIcon(theme.DocumentSaveIcon()),
				nil,
				fixedLabel("Save Name"),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(sv.filtered) {
				return
			}
			s := sv.filtered[id]
			box := obj.(*fyne.Container)
			icon := box.Objects[1].(*widget.Icon)
			label := box.Objects[0].(*widget.Label)

			isActive := sv.activeInfo != nil && sv.activeInfo.Name == s.Name && sv.activeInfo.ModName == s.ModName
			if isActive {
				icon.SetResource(theme.ConfirmIcon())
				label.SetText(fmt.Sprintf("%s  [Mod: %s]  ★ ACTIVE", s.Name, s.ModName))
			} else {
				icon.SetResource(theme.DocumentSaveIcon())
				label.SetText(fmt.Sprintf("%s  [Mod: %s]", s.Name, s.ModName))
			}
		},
	)

	sv.savesList.OnSelected = func(id widget.ListItemID) {
		if id >= 0 && id < len(sv.filtered) {
			sv.selectedID = sv.filtered[id].ID
			sv.showSaveDetails(sv.filtered[id])
		}
	}

	// Details Pane - Splash Image
	sv.splashImage = canvas.NewImageFromFile("")
	sv.splashImage.FillMode = canvas.ImageFillContain
	sv.splashImage.ScaleMode = canvas.ImageScaleSmooth
	sv.splashImage.SetMinSize(fyne.NewSize(120, 120))
	sv.splashContainer = container.NewPadded(sv.splashImage)
	sv.splashContainer.Hide()

	sv.nameLabel = fixedLabelWithStyle("-", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	sv.modLabel = fixedLabel("-")
	sv.statusLabel = fixedLabel("-")
	sv.dateLabel = fixedLabel("-")
	sv.pathLabel = fixedLabel("-")

	sv.loadBtn = widget.NewButtonWithIcon("Load This Save", theme.MediaPlayIcon(), func() {
		sv.loadSelectedSave()
	})
	sv.loadBtn.Importance = widget.HighImportance
	sv.loadBtn.Disable()

	sv.copyBtn = widget.NewButtonWithIcon("Copy / Change Mod", theme.ContentCopyIcon(), func() {
		sv.showCopySaveDialog()
	})
	sv.copyBtn.Disable()

	sv.deleteBtn = widget.NewButtonWithIcon("Delete Save", theme.DeleteIcon(), func() {
		sv.deleteSelectedSave()
	})
	sv.deleteBtn.Importance = widget.DangerImportance
	sv.deleteBtn.Disable()

	detailsForm := widget.NewForm(
		widget.NewFormItem("Save Name:", sv.nameLabel),
		widget.NewFormItem("Associated Mod:", sv.modLabel),
		widget.NewFormItem("Current Status:", sv.statusLabel),
		widget.NewFormItem("Last Saved:", sv.dateLabel),
		widget.NewFormItem("Save Path:", sv.pathLabel),
	)

	actionButtons := container.NewGridWithColumns(3,
		sv.loadBtn,
		sv.copyBtn,
		sv.deleteBtn,
	)

	bottomInfo := container.NewVBox(
		detailsForm,
		widget.NewSeparator(),
		actionButtons,
	)

	detailsCard := widget.NewCard("Save Profile Details", "", container.NewBorder(
		nil,
		bottomInfo,
		nil,
		nil,
		sv.splashContainer,
	))

	// Header & Actions - Single Row
	saveCurrentBtn := widget.NewButtonWithIcon("Save Current Game", theme.DocumentSaveIcon(), func() {
		sv.showSaveCurrentDialog()
	})
	saveCurrentBtn.Importance = widget.HighImportance

	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		sv.Refresh()
	})

	sv.activeStatus = fixedLabel("Active Save: Detecting...")

	sv.filterSelect = widget.NewSelect([]string{"All Mods"}, func(selected string) {
		sv.applyFilter(selected)
	})
	sv.filterSelect.SetSelected("All Mods")

	sv.headerText = fixedLabelWithStyle(help.GameDisplayName(sv.game)+" Saves", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	topHeader := container.NewBorder(
		nil,
		nil,
		nil,
		container.NewHBox(saveCurrentBtn, refreshBtn),
		sv.headerText,
	)

	filterBar := container.NewBorder(
		nil,
		nil,
		widget.NewLabel("Filter by Mod:"),
		nil,
		sv.filterSelect,
	)

	leftPane := container.NewBorder(
		container.NewVBox(
			topHeader,
			sv.activeStatus,
			wrapMuted("Progress is auto-saved when switching mods or loading another slot."),
			filterBar,
			widget.NewSeparator(),
		),
		nil,
		nil,
		nil,
		sv.savesList,
	)

	split := container.NewHSplit(leftPane, detailsCard)
	split.SetOffset(0.55)

	sv.container = container.NewBorder(nil, nil, nil, nil, split)
}

func (sv *SavesView) getAvailableModOptions() []string {
	modSet := map[string]bool{
		"Vanilla": true,
	}

	if mods, err := help.GetModsForGame(sv.game); err == nil {
		for _, m := range mods {
			modSet[m.Name] = true
		}
	}

	for _, s := range sv.saves {
		if s.ModName != "" {
			modSet[s.ModName] = true
		}
	}

	options := []string{"Vanilla"}
	for m := range modSet {
		if m != "Vanilla" {
			options = append(options, m)
		}
	}
	return options
}

func (sv *SavesView) Refresh() {
	displayName := help.GameDisplayName(sv.game)
	activeInfo, _ := help.GetActiveSaveInfoForGame(sv.game)
	sv.activeInfo = activeInfo

	if activeInfo != nil && activeInfo.Name != "" {
		sv.activeStatus.SetText(fmt.Sprintf("Active Save in %s: '%s' (Mod: %s)", displayName, activeInfo.Name, activeInfo.ModName))
	} else {
		if help.HasActiveSaveFiles(help.GameSaveDir(sv.game)) {
			sv.activeStatus.SetText(fmt.Sprintf("Active Save in %s: Untracked save files present", displayName))
		} else {
			sv.activeStatus.SetText(fmt.Sprintf("Active Save in %s: No active save files", displayName))
		}
	}

	saves, err := help.GetSavesForGame(sv.game, "")
	if err != nil {
		sv.logger.Log(fmt.Sprintf("Failed to load saves: %v", err))
		return
	}
	sv.saves = saves

	// Update filter options
	currentFilter := "All Mods"
	if sv.filterSelect != nil && sv.filterSelect.Selected != "" {
		currentFilter = sv.filterSelect.Selected
	}

	options := []string{"All Mods"}
	options = append(options, sv.getAvailableModOptions()...)
	if sv.filterSelect != nil {
		sv.filterSelect.Options = options
		sv.filterSelect.SetSelected(currentFilter)
	}

	sv.applyFilter(currentFilter)
}

func (sv *SavesView) applyFilter(modFilter string) {
	if modFilter == "All Mods" || modFilter == "" {
		sv.filtered = sv.saves
	} else {
		sv.filtered = nil
		for _, s := range sv.saves {
			if strings.EqualFold(s.ModName, modFilter) {
				sv.filtered = append(sv.filtered, s)
			}
		}
	}

	sv.savesList.Refresh()

	if len(sv.filtered) == 0 {
		sv.selectedID = -1
		sv.splashContainer.Hide()
		sv.nameLabel.SetText("No saves yet")
		sv.modLabel.SetText("-")
		sv.statusLabel.SetText("Click 'Save Current Game' to snapshot your active run.")
		sv.dateLabel.SetText("-")
		sv.pathLabel.SetText("-")
		sv.loadBtn.Disable()
		sv.copyBtn.Disable()
		sv.deleteBtn.Disable()
	} else {
		selectedIdx := 0
		if sv.selectedID != -1 {
			for i, s := range sv.filtered {
				if s.ID == sv.selectedID {
					selectedIdx = i
					break
				}
			}
		}
		sv.selectedID = sv.filtered[selectedIdx].ID
		sv.savesList.Select(selectedIdx)
		sv.showSaveDetails(sv.filtered[selectedIdx])
	}
}

func (sv *SavesView) showSaveDetails(s help.SaveRecord) {
	sv.nameLabel.SetText(s.Name)
	sv.modLabel.SetText(s.ModName)

	isActive := sv.activeInfo != nil && sv.activeInfo.Name == s.Name && sv.activeInfo.ModName == s.ModName
	if isActive {
		sv.statusLabel.SetText("★ Currently Active in " + help.GameDisplayName(sv.game))
	} else {
		sv.statusLabel.SetText("Inactive")
	}

	sv.dateLabel.SetText(s.CreatedAt.Local().Format("2006-01-02 15:04:05"))
	sv.pathLabel.SetText(s.Path)

	// Display splash image for the mod this save belongs to
	splashPath := help.GetSaveSplashImageForGame(sv.game, s.Name, s.ModName)
	if splashPath != "" {
		sv.splashImage.File = splashPath
		sv.splashImage.Refresh()
		sv.splashContainer.Show()
	} else {
		sv.splashContainer.Hide()
	}

	sv.loadBtn.Enable()
	sv.copyBtn.Enable()
	sv.deleteBtn.Enable()
}

func (sv *SavesView) getSelectedSave() *help.SaveRecord {
	for _, s := range sv.filtered {
		if s.ID == sv.selectedID {
			return &s
		}
	}
	return nil
}

func (sv *SavesView) loadSelectedSave() {
	s := sv.getSelectedSave()
	if s == nil {
		return
	}

	game := sv.game
	displayName := help.GameDisplayName(game)
	activeDir := help.GameSaveDir(game)
	hasFiles := help.HasActiveSaveFiles(activeDir)
	activeInfo, _ := help.GetActiveSaveInfoForGame(game)

	doLoad := func() {
		sv.logger.Log(fmt.Sprintf("Loading save '%s' (mod: %s)...", s.Name, s.ModName))
		go func() {
			if err := help.LoadSaveForGame(game, s.Name, s.ModName, sv.logger.Log); err != nil {
				fyne.Do(func() { dialog.ShowError(err, sv.window) })
				return
			}
			fyne.Do(func() {
				sv.Refresh()
				dialog.ShowInformation("Save Loaded", fmt.Sprintf("Save '%s' (mod: %s) is now loaded and active in %s!", s.Name, s.ModName, displayName), sv.window)
			})
		}()
	}

	if hasFiles && (activeInfo == nil || activeInfo.Name == "") {
		// Untracked active save! Prompt user to save it before loading
		nameEntry := widget.NewEntry()
		nameEntry.SetText("Previous Run")

		modOptions := sv.getAvailableModOptions()
		modSelect := widget.NewSelect(modOptions, nil)
		modSelect.SetSelected("Vanilla")

		form := widget.NewForm(
			widget.NewFormItem("Save Profile Name:", nameEntry),
			widget.NewFormItem("Associated Mod:", modSelect),
		)

		d := dialog.NewCustomConfirm(
			"Save Active Game Progress",
			"Save & Load Target",
			"Cancel",
			container.NewVBox(
				widget.NewLabel(fmt.Sprintf("Active save files were detected in %s without a save profile name.\nPlease name your current save to preserve your progress before loading:", displayName)),
				form,
			),
			func(confirm bool) {
				if !confirm {
					return
				}
				saveName := strings.TrimSpace(nameEntry.Text)
				if saveName == "" {
					saveName = "untracked_save"
				}
				modName := modSelect.Selected
				if modName == "" {
					modName = "Vanilla"
				}
				go func() {
					if _, err := help.SaveCurrentGameForGame(game, saveName, modName, true, sv.logger.Log); err != nil {
						fyne.Do(func() { dialog.ShowError(err, sv.window) })
						return
					}
					doLoad()
				}()
			},
			sv.window,
		)
		d.Resize(fyne.NewSize(500, 240))
		d.Show()
		return
	}

	dialog.ShowConfirm(
		"Load Save",
		fmt.Sprintf("Load save '%s' (mod: %s)?\n\nYour current game progress will be automatically auto-saved before loading.", s.Name, s.ModName),
		func(confirm bool) {
			if !confirm {
				return
			}
			doLoad()
		},
		sv.window,
	)
}

func (sv *SavesView) showSaveCurrentDialog() {
	nameEntry := widget.NewEntry()
	defaultMod := "Vanilla"
	if sv.activeInfo != nil && sv.activeInfo.Name != "" {
		nameEntry.SetText(sv.activeInfo.Name)
		if sv.activeInfo.ModName != "" {
			defaultMod = sv.activeInfo.ModName
		}
	} else {
		nameEntry.SetPlaceHolder("e.g. Pacifist Run, Before Sans...")
	}

	modOptions := sv.getAvailableModOptions()
	modSelect := widget.NewSelect(modOptions, nil)
	modSelect.SetSelected(defaultMod)

	form := widget.NewForm(
		widget.NewFormItem("Save Name:", nameEntry),
		widget.NewFormItem("Associated Mod:", modSelect),
	)

	game := sv.game
	displayName := help.GameDisplayName(game)
	d := dialog.NewCustomConfirm(
		"Save Current Game",
		"Save Progress",
		"Cancel",
		container.NewVBox(
			widget.NewLabel(fmt.Sprintf("Create or update a save slot from your active %s game files:", displayName)),
			form,
		),
		func(confirm bool) {
			if !confirm {
				return
			}
			saveName := strings.TrimSpace(nameEntry.Text)
			if saveName == "" {
				dialog.ShowError(fmt.Errorf("save name cannot be empty"), sv.window)
				return
			}
			modName := modSelect.Selected
			if modName == "" {
				modName = "Vanilla"
			}

			go func() {
				rec, err := help.SaveCurrentGameForGame(game, saveName, modName, true, sv.logger.Log)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, sv.window)
						return
					}
					sv.selectedID = rec.ID
					sv.Refresh()
					dialog.ShowInformation("Game Saved", fmt.Sprintf("Current game successfully saved as '%s' (mod: %s)!", saveName, modName), sv.window)
				})
			}()
		},
		sv.window,
	)

	d.Resize(fyne.NewSize(480, 220))
	d.Show()
}

func (sv *SavesView) showCopySaveDialog() {
	s := sv.getSelectedSave()
	if s == nil {
		return
	}

	nameEntry := widget.NewEntry()
	nameEntry.SetText(s.Name + "_copy")

	modOptions := sv.getAvailableModOptions()
	modSelect := widget.NewSelect(modOptions, nil)
	modSelect.SetSelected(s.ModName)

	form := widget.NewForm(
		widget.NewFormItem("Original Save:", fixedLabel(fmt.Sprintf("%s (%s)", s.Name, s.ModName))),
		widget.NewFormItem("New Save Name:", nameEntry),
		widget.NewFormItem("Target Mod:", modSelect),
	)

	d := dialog.NewCustomConfirm(
		"Duplicate / Transfer Save",
		"Make Copy",
		"Cancel",
		container.NewVBox(
			widget.NewLabel("Create a duplicate of this save and optionally change its associated mod:"),
			form,
		),
		func(confirm bool) {
			if !confirm {
				return
			}
			newName := strings.TrimSpace(nameEntry.Text)
			if newName == "" {
				dialog.ShowError(fmt.Errorf("new save name cannot be empty"), sv.window)
				return
			}
			newMod := modSelect.Selected
			if newMod == "" {
				newMod = s.ModName
			}

			game := sv.game
			go func() {
				rec, err := help.CopySaveAndChangeModForGame(game, s.Name, s.ModName, newName, newMod, sv.logger.Log)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, sv.window)
						return
					}
					sv.selectedID = rec.ID
					sv.Refresh()
					dialog.ShowInformation("Save Copied", fmt.Sprintf("Save successfully copied to '%s' (mod: %s)!", rec.Name, rec.ModName), sv.window)
				})
			}()
		},
		sv.window,
	)

	d.Resize(fyne.NewSize(500, 240))
	d.Show()
}

func (sv *SavesView) deleteSelectedSave() {
	s := sv.getSelectedSave()
	if s == nil {
		return
	}

	dialog.ShowConfirm(
		"Delete Save Slot",
		fmt.Sprintf("Are you sure you want to delete save '%s' (mod: %s)?\nThis will remove the save folder from disk.", s.Name, s.ModName),
		func(confirm bool) {
			if !confirm {
				return
			}
			game := sv.game
			go func() {
				if err := help.DeleteSaveForGame(game, s.Name, s.ModName, sv.logger.Log); err != nil {
					fyne.Do(func() { dialog.ShowError(err, sv.window) })
					return
				}
				fyne.Do(func() {
					sv.selectedID = -1
					sv.Refresh()
				})
			}()
		},
		sv.window,
	)
}
