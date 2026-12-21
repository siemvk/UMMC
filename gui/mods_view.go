package gui

import (
	"UMMC/help"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const VanillaModID = -1

var VanillaMod = help.ModRecord{
	ID:    VanillaModID,
	Name:  "Undertale (Original)",
	Maker: "Toby Fox",
	Base:  "Vanilla",
}

type ModsView struct {
	window     fyne.Window
	logger     *ActivityLogger
	game       string
	container  *fyne.Container
	headerText *widget.Label
	modList    *widget.List
	mods       []help.ModRecord
	selectedID int

	// Details widgets
	splashImage     *canvas.Image
	splashContainer *fyne.Container
	nameLabel       *widget.Label
	makerLabel      *widget.Label
	baseLabel       *widget.Label
	applyBtn        *widget.Button
	editBtn         *widget.Button
	deleteBtn       *widget.Button
}

func vanillaModForGame(game string) help.ModRecord {
	return help.ModRecord{
		ID:    VanillaModID,
		Name:  help.GameDisplayName(game) + " (Original)",
		Maker: "Toby Fox",
		Base:  "Vanilla",
		Game:  help.NormalizeGame(game),
	}
}

func NewModsView(win fyne.Window, logger *ActivityLogger, game string) *ModsView {
	mv := &ModsView{
		window:     win,
		logger:     logger,
		game:       help.NormalizeGame(game),
		selectedID: VanillaModID,
	}

	mv.buildUI()
	mv.Refresh()
	return mv
}

func (mv *ModsView) SetGame(game string) {
	mv.game = help.NormalizeGame(game)
	mv.selectedID = VanillaModID
	if mv.headerText != nil {
		mv.headerText.SetText("Installed " + help.GameDisplayName(mv.game) + " Mods")
	}
	mv.Refresh()
}

func (mv *ModsView) Container() *fyne.Container {
	return mv.container
}

func (mv *ModsView) buildUI() {
	// Mod List Widget
	mv.modList = widget.NewList(
		func() int {
			return len(mv.mods)
		},
		func() fyne.CanvasObject {
			return container.NewBorder(
				nil,
				nil,
				widget.NewIcon(theme.FolderIcon()),
				nil,
				fixedLabel("Mod Name"),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(mv.mods) {
				return
			}
			m := mv.mods[id]
			box := obj.(*fyne.Container)
			icon := box.Objects[1].(*widget.Icon)
			label := box.Objects[0].(*widget.Label)
			if m.ID == VanillaModID {
				icon.SetResource(theme.HomeIcon())
				label.SetText(fmt.Sprintf("%s  •  Original macOS", m.Name))
			} else {
				icon.SetResource(theme.FolderIcon())
				baseKind := "Windows base"
				if !strings.HasSuffix(m.Base, "-w") {
					baseKind = "macOS base"
				}
				label.SetText(fmt.Sprintf("%s  •  %s  (%s)", m.Name, m.Maker, baseKind))
			}
		},
	)

	mv.modList.OnSelected = func(id widget.ListItemID) {
		if id >= 0 && id < len(mv.mods) {
			mv.selectedID = mv.mods[id].ID
			mv.showModDetails(mv.mods[id])
		}
	}

	// Details Pane
	mv.splashImage = canvas.NewImageFromFile("")
	mv.splashImage.FillMode = canvas.ImageFillContain
	mv.splashImage.ScaleMode = canvas.ImageScaleSmooth
	mv.splashImage.SetMinSize(fyne.NewSize(120, 120))
	mv.splashContainer = container.NewPadded(mv.splashImage)
	mv.splashContainer.Hide()

	mv.nameLabel = fixedLabelWithStyle("-", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	mv.makerLabel = fixedLabel("-")
	mv.baseLabel = fixedLabel("-")

	mv.applyBtn = widget.NewButtonWithIcon("Apply Mod", theme.ConfirmIcon(), func() {
		mv.applySelectedMod()
	})
	mv.applyBtn.Importance = widget.HighImportance
	mv.applyBtn.Disable()

	mv.editBtn = widget.NewButtonWithIcon("Edit Metadata", theme.DocumentCreateIcon(), func() {
		mv.showEditModDialog()
	})
	mv.editBtn.Disable()

	mv.deleteBtn = widget.NewButtonWithIcon("Delete Mod", theme.DeleteIcon(), func() {
		mv.deleteSelectedMod()
	})
	mv.deleteBtn.Importance = widget.DangerImportance
	mv.deleteBtn.Disable()

	detailsForm := widget.NewForm(
		widget.NewFormItem("Mod Name:", mv.nameLabel),
		widget.NewFormItem("Author / Maker:", mv.makerLabel),
		widget.NewFormItem("Target Base:", mv.baseLabel),
	)

	// Single row for details action buttons
	actionButtons := container.NewGridWithColumns(3,
		mv.applyBtn,
		mv.editBtn,
		mv.deleteBtn,
	)

	bottomInfo := container.NewVBox(
		detailsForm,
		widget.NewSeparator(),
		actionButtons,
	)

	detailsCard := widget.NewCard("Mod Details", "", container.NewBorder(
		nil,
		bottomInfo,
		nil,
		nil,
		mv.splashContainer,
	))

	// Left Side List Header & Actions - Single Row
	addBtn := widget.NewButtonWithIcon("Add", theme.ContentAddIcon(), func() {
		mv.showAddModDialog("", "")
	})
	quickPatchBtn := widget.NewButtonWithIcon("Quick Patch", theme.DocumentCreateIcon(), func() {
		mv.showQuickPatchDialog("")
	})
	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		mv.Refresh()
	})

	mv.headerText = fixedLabelWithStyle("Installed "+help.GameDisplayName(mv.game)+" Mods", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	topHeader := container.NewBorder(
		nil,
		nil,
		nil,
		container.NewHBox(addBtn, quickPatchBtn, refreshBtn),
		mv.headerText,
	)

	leftPane := container.NewBorder(
		container.NewVBox(
			topHeader,
			wrapMuted("Drop a mod folder, .zip, or .xdelta here — or click Add."),
			widget.NewSeparator(),
		),
		nil,
		nil,
		nil,
		mv.modList,
	)

	// Split Container
	split := container.NewHSplit(leftPane, detailsCard)
	split.SetOffset(0.55)

	mv.container = container.NewBorder(nil, nil, nil, nil, split)
}

func (mv *ModsView) Refresh() {
	mods, err := help.GetModsForGame(mv.game)
	if err != nil {
		mv.logger.Log(fmt.Sprintf("Failed to load mods: %v", err))
		mods = nil
	}

	// Always include Vanilla game at index 0
	mv.mods = append([]help.ModRecord{vanillaModForGame(mv.game)}, mods...)
	mv.modList.Refresh()

	// Maintain selection or default to Vanilla, and always refresh details
	// (Fyne won't fire OnSelected if the same index stays selected after a game switch).
	selectedIdx := 0
	for i, m := range mv.mods {
		if m.ID == mv.selectedID {
			selectedIdx = i
			break
		}
	}
	mv.selectedID = mv.mods[selectedIdx].ID
	mv.modList.Select(selectedIdx)
	mv.showModDetails(mv.mods[selectedIdx])
}

func (mv *ModsView) showModDetails(m help.ModRecord) {
	mv.nameLabel.SetText(m.Name)
	mv.makerLabel.SetText(m.Maker)
	mv.baseLabel.SetText(m.Base)

	var splashPath string

	if m.ID == VanillaModID {
		splashPath = help.GetDefaultSplashImageForGame(mv.game)
		mv.baseLabel.SetText("Original macOS backup (restores clean game & vanilla save)")
		mv.applyBtn.SetText("Restore Vanilla")
		mv.applyBtn.SetIcon(theme.ConfirmIcon())
		mv.applyBtn.Enable()
		mv.editBtn.Disable()
		mv.deleteBtn.Disable()
	} else {
		splashPath = help.GetModSplashImageForGame(mv.game, m.Name)
		mv.applyBtn.SetText("Play")
		mv.applyBtn.SetIcon(theme.MediaPlayIcon())
		mv.applyBtn.Enable()
		mv.editBtn.Enable()
		mv.deleteBtn.Enable()

		tags := []string{"Windows base"}
		if !strings.HasSuffix(m.Base, "-w") {
			tags[0] = "macOS base"
		}
		if m.InstallToAppRoot {
			tags = append(tags, "App Root")
		}
		if m.UseButterscotch {
			tags = append(tags, "Butterscotch")
		}
		if m.UseVanillaSaves {
			tags = append(tags, "Shared Vanilla Saves")
		}
		verLabel := help.FormatVersionLabel(m.Base, strings.TrimSuffix(m.Base, "-w") == strings.TrimSuffix(help.GameDefaultVersion(mv.game), "-w"), help.GetVersionNicknames(mv.game))
		mv.baseLabel.SetText(fmt.Sprintf("%s  (%s)", verLabel, strings.Join(tags, " • ")))
	}

	if splashPath != "" {
		mv.splashImage.File = splashPath
		mv.splashImage.Show()
		mv.splashContainer.Show()
		mv.splashImage.Refresh()
	} else {
		mv.splashImage.File = ""
		mv.splashImage.Hide()
		mv.splashContainer.Hide()
		mv.splashImage.Refresh()
	}
}

func (mv *ModsView) getSelectedMod() *help.ModRecord {
	for _, m := range mv.mods {
		if m.ID == mv.selectedID {
			return &m
		}
	}
	return nil
}

func (mv *ModsView) applySelectedMod() {
	m := mv.getSelectedMod()
	if m == nil {
		return
	}
	mv.switchModWithSaveHandling(*m, m.ID != VanillaModID)
}

func (mv *ModsView) showEditModDialog() {
	m := mv.getSelectedMod()
	if m == nil || m.ID == VanillaModID {
		return
	}

	nameEntry := widget.NewEntry()
	nameEntry.SetText(m.Name)

	makerEntry := widget.NewEntry()
	makerEntry.SetText(m.Maker)

	cleanBase := strings.TrimSuffix(m.Base, "-w")
	baseLabels, rawBaseByLabel := availableVersionChoices(mv.game, cleanBase)
	baseSelect := widget.NewSelect(baseLabels, nil)
	for label, raw := range rawBaseByLabel {
		if raw == cleanBase {
			baseSelect.SetSelected(label)
			break
		}
	}

	isMacCheck := widget.NewCheck("macOS Mod (Mac Mode: unchecked = Windows data mod)", nil)
	isMacCheck.SetChecked(!strings.HasSuffix(m.Base, "-w"))

	rootModeCheck := widget.NewCheck("Install to App Root (Root Mode: for custom macOS runners)", nil)
	rootModeCheck.SetChecked(m.InstallToAppRoot)

	var butterscotchCheck *widget.Check
	if help.IsButterscotchInstalled() {
		butterscotchCheck = widget.NewCheck("Use Butterscotch Runtime (experimental native GameMaker runner)", nil)
		butterscotchCheck.SetChecked(m.UseButterscotch)
	}

	vanillaSavesCheck := widget.NewCheck("Use Vanilla save files (shared with original game)", nil)
	vanillaSavesCheck.SetChecked(m.UseVanillaSaves)

	form := widget.NewForm(
		widget.NewFormItem("Mod Name:", nameEntry),
		widget.NewFormItem("Author / Maker:", makerEntry),
		widget.NewFormItem("Target Base:", baseSelect),
		widget.NewFormItem("", isMacCheck),
		widget.NewFormItem("", rootModeCheck),
	)
	if butterscotchCheck != nil {
		form.Append("", butterscotchCheck)
	}
	form.Append("", vanillaSavesCheck)

	d := dialog.NewCustomConfirm(
		"Edit Mod Metadata",
		"Save Changes",
		"Cancel",
		container.NewVBox(
			fixedLabel(fmt.Sprintf("Update metadata and configuration for mod '%s':", m.Name)),
			form,
		),
		func(confirm bool) {
			if !confirm {
				return
			}
			newName := strings.TrimSpace(nameEntry.Text)
			if newName == "" {
				dialog.ShowError(fmt.Errorf("mod name cannot be empty"), mv.window)
				return
			}
			newMaker := strings.TrimSpace(makerEntry.Text)
			newBase := rawBaseByLabel[baseSelect.Selected]
			isMac := isMacCheck.Checked
			rootMode := rootModeCheck.Checked
			useButterscotch := m.UseButterscotch
			if butterscotchCheck != nil {
				useButterscotch = butterscotchCheck.Checked
			}
			useVanilla := vanillaSavesCheck.Checked

			mv.logger.Log(fmt.Sprintf("Updating metadata for mod '%s'...", m.Name))
			go func() {
				updated, err := help.UpdateModMetadataAction(m.ID, newName, newMaker, newBase, isMac, useVanilla, rootMode, useButterscotch, mv.logger.Log)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, mv.window)
						return
					}
					mv.selectedID = updated.ID
					mv.Refresh()
					dialog.ShowInformation("Mod Updated", fmt.Sprintf("Mod '%s' updated.", updated.Name), mv.window)
				})
			}()
		},
		mv.window,
	)

	d.Resize(fyne.NewSize(520, 390))
	d.Show()
}

func (mv *ModsView) switchModWithSaveHandling(m help.ModRecord, andLaunch bool) {
	targetModName := m.Name
	if m.ID == VanillaModID || m.UseVanillaSaves {
		targetModName = "Vanilla"
	}

	activeDir := help.GameSaveDir(mv.game)
	hasFiles := help.HasActiveSaveFiles(activeDir)
	activeInfo, _ := help.GetActiveSaveInfoForGame(mv.game)
	displayName := help.GameDisplayName(mv.game)

	proceedToLoadModSave := func() {
		mv.prepareAndLoadTargetModSave(m, targetModName, andLaunch)
	}

	// 1. Automatically preserve current game progress (no modal prompt blocking play)
	if hasFiles {
		saveName := fmt.Sprintf("Before %s", m.Name)
		modName := "Vanilla"
		if activeInfo != nil && activeInfo.Name != "" {
			saveName = activeInfo.Name
			if activeInfo.ModName != "" {
				modName = activeInfo.ModName
			}
		} else if m.ID == VanillaModID {
			saveName = fmt.Sprintf("Original Run %s", time.Now().Format("2006-01-02"))
		}
		mv.logger.Log(fmt.Sprintf("Auto-saving current %s progress as '%s' (%s)...", displayName, saveName, modName))
		if _, err := help.SaveCurrentGameForGame(mv.game, saveName, modName, true, mv.logger.Log); err != nil {
			mv.logger.Log(fmt.Sprintf("Warning: Failed to auto-save current game: %v", err))
		}
	}
	proceedToLoadModSave()
}

func (mv *ModsView) prepareAndLoadTargetModSave(m help.ModRecord, targetModName string, andLaunch bool) {
	game := mv.game
	// If active save is already the target mod and tracked, proceed directly
	activeInfo, _ := help.GetActiveSaveInfoForGame(game)
	if activeInfo != nil && strings.EqualFold(activeInfo.ModName, targetModName) && activeInfo.Name != "" {
		mv.finishApplyingAndLaunching(m, andLaunch)
		return
	}

	saves, err := help.GetSavesForGame(game, targetModName)
	if err != nil {
		saves = nil
	}

	if len(saves) == 1 {
		// Exactly 1 save for target mod: load it directly
		mv.logger.Log(fmt.Sprintf("Loading save '%s' for mod '%s'...", saves[0].Name, targetModName))
		go func() {
			if err := help.LoadSaveForGame(game, saves[0].Name, targetModName, mv.logger.Log); err != nil {
				fyne.Do(func() { dialog.ShowError(err, mv.window) })
				return
			}
			mv.finishApplyingAndLaunching(m, andLaunch)
		}()
		return
	}

	if len(saves) > 1 {
		// Multiple saves exist for target mod: let user select which one to load
		var options []string
		for _, s := range saves {
			options = append(options, s.Name)
		}
		saveSelect := widget.NewSelect(options, nil)
		saveSelect.SetSelected(saves[0].Name)

		form := widget.NewForm(
			widget.NewFormItem("Select Save Slot:", saveSelect),
		)

		d := dialog.NewCustomConfirm(
			fmt.Sprintf("Select Save for %s", targetModName),
			"Load Selected Save",
			"Cancel",
			container.NewVBox(
				fixedLabel(fmt.Sprintf("Multiple save profiles were found for '%s'. Which save would you like to load?", targetModName)),
				form,
			),
			func(confirm bool) {
				if !confirm {
					mv.logger.Log("Mod switch cancelled.")
					return
				}
				chosenSave := saveSelect.Selected
				if chosenSave == "" {
					chosenSave = saves[0].Name
				}
				go func() {
					if err := help.LoadSaveForGame(game, chosenSave, targetModName, mv.logger.Log); err != nil {
						fyne.Do(func() { dialog.ShowError(err, mv.window) })
						return
					}
					mv.finishApplyingAndLaunching(m, andLaunch)
				}()
			},
			mv.window,
		)
		d.Resize(fyne.NewSize(480, 200))
		d.Show()
		return
	}

	// len(saves) == 0: Automatically initialize "Save 1" (no nagging dialog).
	go func() {
		if _, err := help.CreateEmptySaveForGame(game, "Save 1", targetModName, mv.logger.Log); err != nil {
			fyne.Do(func() { dialog.ShowError(err, mv.window) })
			return
		}
		if err := help.LoadSaveForGame(game, "Save 1", targetModName, mv.logger.Log); err != nil {
			fyne.Do(func() { dialog.ShowError(err, mv.window) })
			return
		}
		mv.finishApplyingAndLaunching(m, andLaunch)
	}()
}

func (mv *ModsView) finishApplyingAndLaunching(m help.ModRecord, andLaunch bool) {
	game := mv.game
	displayName := help.GameDisplayName(game)
	go func() {
		if m.ID == VanillaModID {
			mv.logger.Log(fmt.Sprintf("Restoring vanilla %s assets...", displayName))
			if err := help.RestoreCleanBackup(game, mv.logger.Log); err != nil {
				fyne.Do(func() { dialog.ShowError(err, mv.window) })
				return
			}
			mv.logger.Log(fmt.Sprintf("%s (Vanilla) ready.", displayName))
		} else {
			mv.logger.Log(fmt.Sprintf("Applying mod '%s' assets...", m.Name))
			if err := help.ApplyModAction(fmt.Sprintf("%d", m.ID), mv.logger.Log); err != nil {
				fyne.Do(func() { dialog.ShowError(err, mv.window) })
				return
			}
			mv.logger.Log(fmt.Sprintf("Mod '%s' applied successfully!", m.Name))
		}

		if andLaunch {
			mv.logger.Log(fmt.Sprintf("Launching %s...", displayName))
			if err := help.LaunchGame(game, mv.logger.Log); err != nil {
				fyne.Do(func() { dialog.ShowError(err, mv.window) })
				return
			}
			mv.logger.Log(fmt.Sprintf("%s is running!", displayName))
		} else {
			fyne.Do(func() {
				dialog.ShowInformation("Mod Ready", fmt.Sprintf("Mod '%s' and its save data are ready!", m.Name), mv.window)
			})
		}
	}()
}

func (mv *ModsView) deleteSelectedMod() {
	m := mv.getSelectedMod()
	if m == nil || m.ID == VanillaModID {
		return
	}

	dialog.ShowConfirm(
		"Delete Mod",
		fmt.Sprintf("Are you sure you want to delete '%s'? This will remove the mod folder and database record.", m.Name),
		func(confirm bool) {
			if !confirm {
				return
			}
			go func() {
				if err := help.RemoveModAction(fmt.Sprintf("%d", m.ID), mv.logger.Log); err != nil {
					fyne.Do(func() { dialog.ShowError(err, mv.window) })
					return
				}
				fyne.Do(func() { mv.Refresh() })
			}()
		},
		mv.window,
	)
}

// HandleDroppedPaths handles files/folders dragged onto the UMMC window.
func (mv *ModsView) HandleDroppedPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	p := paths[0]
	info, err := os.Stat(p)
	if err != nil {
		dialog.ShowError(fmt.Errorf("could not read dropped item: %w", err), mv.window)
		return
	}
	if info.IsDir() {
		mv.showAddModDialog(p, "")
		return
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".xdelta", ".patch":
		mv.showQuickPatchDialog(p)
	case ".zip":
		mv.logger.Log(fmt.Sprintf("Extracting dropped mod archive %s...", filepath.Base(p)))
		go func() {
			modDir, cleanupDir, err := help.ExtractModZip(p, mv.logger.Log)
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(fmt.Errorf("failed to extract mod zip: %w", err), mv.window)
					return
				}
				mv.showAddModDialog(modDir, cleanupDir)
			})
		}()
	default:
		dialog.ShowInformation("Unsupported File", fmt.Sprintf("Drop a mod folder, .zip archive, or .xdelta/.patch file.\n\nIgnored: %s", filepath.Base(p)), mv.window)
	}
}

func (mv *ModsView) showAddModDialog(prefillFolder, cleanupDir string) {
	folderEntry := widget.NewEntry()
	folderEntry.SetPlaceHolder("/path/to/mod/folder")

	nameEntry := widget.NewEntry()
	nameEntry.SetPlaceHolder("Mod Name (e.g. Redux)")

	makerEntry := widget.NewEntry()
	makerEntry.SetPlaceHolder("Author Name (e.g. Toby)")

	baseLabels, rawBaseByLabel := availableVersionChoices(mv.game)
	baseSelect := widget.NewSelect(baseLabels, nil)
	baseSelect.SetSelected(baseLabels[0])

	isMacCheck := widget.NewCheck("macOS Mod (Mac Mode: unchecked = Windows data mod)", nil)
	rootModeCheck := widget.NewCheck("Install to App Root (Root Mode: for custom macOS runners)", nil)

	var butterscotchCheck *widget.Check
	if help.IsButterscotchInstalled() {
		butterscotchCheck = widget.NewCheck("Use Butterscotch Runtime (experimental native GameMaker runner)", nil)
	}

	vanillaSavesCheck := widget.NewCheck("Use Vanilla save files (shared with original game)", nil)
	forceCheck := widget.NewCheck("Force overwrite existing mod folder", nil)

	updateFromFolder := func(dirPath string) {
		folderEntry.SetText(dirPath)
		if nameEntry.Text == "" {
			nameEntry.SetText(filepath.Base(dirPath))
		}
		cfg, err := help.ReadModConfig(dirPath)
		if err == nil && cfg != nil {
			if cfg.Metadata.Name != "" {
				nameEntry.SetText(cfg.Metadata.Name)
			}
			if cfg.Metadata.Author != "" {
				makerEntry.SetText(cfg.Metadata.Author)
			}
			if cfg.Metadata.GameVersion != "" {
				ver := strings.TrimSuffix(cfg.Metadata.GameVersion, "-w")
				baseLabels, rawBaseByLabel = availableVersionChoices(mv.game, ver)
				baseSelect.Options = baseLabels
				for label, raw := range rawBaseByLabel {
					if raw == ver {
						baseSelect.SetSelected(label)
						break
					}
				}
				if !strings.HasSuffix(cfg.Metadata.GameVersion, "-w") {
					isMacCheck.SetChecked(true)
				}
			}
			if cfg.Metadata.UseVanillaSaves {
				vanillaSavesCheck.SetChecked(true)
			}
			if cfg.Metadata.InstallToAppRoot {
				rootModeCheck.SetChecked(true)
			}
			if cfg.Metadata.UseButterscotch && butterscotchCheck != nil {
				butterscotchCheck.SetChecked(true)
			}
		}
	}

	if prefillFolder != "" {
		updateFromFolder(prefillFolder)
	}

	pickFolderBtn := widget.NewButtonWithIcon("Browse...", theme.FolderOpenIcon(), func() {
		folderDialog := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil || uri == nil {
				return
			}
			updateFromFolder(uri.Path())
		}, mv.window)
		folderDialog.Show()
	})

	basicForm := widget.NewForm(
		widget.NewFormItem("Mod Folder:", container.NewBorder(nil, nil, nil, pickFolderBtn, folderEntry)),
		widget.NewFormItem("Mod Name:", nameEntry),
		widget.NewFormItem("Author:", makerEntry),
	)

	advForm := widget.NewForm(
		widget.NewFormItem("Base Version:", baseSelect),
		widget.NewFormItem("", isMacCheck),
		widget.NewFormItem("", rootModeCheck),
	)
	if butterscotchCheck != nil {
		advForm.Append("", butterscotchCheck)
	}
	advForm.Append("", vanillaSavesCheck)
	advForm.Append("", forceCheck)

	advanced := widget.NewAccordion(
		widget.NewAccordionItem("More Options (defaults work for most Windows mods)", advForm),
	)

	installing := false
	d := dialog.NewCustomConfirm(
		"Add New Mod",
		"Install",
		"Cancel",
		container.NewVBox(
			widget.NewLabel("Pick a mod folder containing .xdelta patches or game files:"),
			basicForm,
			advanced,
		),
		func(confirm bool) {
			if !confirm {
				return
			}
			folderPath := strings.TrimSpace(folderEntry.Text)
			if folderPath == "" {
				dialog.ShowError(fmt.Errorf("please choose a mod folder"), mv.window)
				return
			}

			name := strings.TrimSpace(nameEntry.Text)
			maker := strings.TrimSpace(makerEntry.Text)
			base := rawBaseByLabel[baseSelect.Selected]
			isMac := isMacCheck.Checked
			rootMode := rootModeCheck.Checked
			useButterscotch := false
			if butterscotchCheck != nil {
				useButterscotch = butterscotchCheck.Checked
			}
			useVanilla := vanillaSavesCheck.Checked
			force := forceCheck.Checked

			installing = true
			game := mv.game
			go func() {
				_, err := help.AddModActionForGame(game, folderPath, name, maker, base, isMac, useVanilla, rootMode, useButterscotch, force, mv.logger.Log)
				if cleanupDir != "" {
					_ = os.RemoveAll(cleanupDir)
				}
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, mv.window)
						return
					}
					mv.Refresh()
				})
			}()
		},
		mv.window,
	)
	if cleanupDir != "" {
		d.SetOnClosed(func() {
			if !installing {
				_ = os.RemoveAll(cleanupDir)
			}
		})
	}

	d.Resize(fyne.NewSize(520, 450))
	d.Show()
}

func (mv *ModsView) showQuickPatchDialog(prefillFile string) {
	game := mv.game
	displayName := help.GameDisplayName(game)

	fileEntry := widget.NewEntry()
	fileEntry.SetPlaceHolder("/path/to/patch.xdelta")
	if prefillFile != "" {
		fileEntry.SetText(prefillFile)
	}

	winDataCheck := widget.NewCheck("Use Windows data.win (auto-downloads patch if needed)", func(checked bool) {})
	winDataCheck.SetChecked(true)
	winHint := ""

	forceCheck := widget.NewCheck("Force patch (disable checksum verification)", nil)

	var targetSelect *widget.Select
	if game == help.GameDeltarune {
		chapters := help.GetDeltaruneChapters("")
		targetSelect = widget.NewSelect(chapters, nil)
		targetSelect.SetSelected(chapters[0])
	}

	pickFileBtn := widget.NewButtonWithIcon("Browse...", theme.FileIcon(), func() {
		fileDialog := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil || reader == nil {
				return
			}
			defer reader.Close()
			fileEntry.SetText(reader.URI().Path())
		}, mv.window)
		fileDialog.SetFilter(storage.NewExtensionFileFilter([]string{".xdelta", ".patch"}))
		fileDialog.Show()
	})

	form := widget.NewForm(
		widget.NewFormItem("Patch File:", container.NewBorder(nil, nil, nil, pickFileBtn, fileEntry)),
	)
	if targetSelect != nil {
		form.Append("Target:", targetSelect)
	}
	form.Append("", winDataCheck)
	form.Append("", forceCheck)

	contentBox := container.NewVBox(
		widget.NewLabel(fmt.Sprintf("Apply a single .xdelta patch directly to %s:", displayName)),
		form,
	)
	if winHint != "" {
		contentBox.Add(wrapMuted(winHint))
	}

	d := dialog.NewCustomConfirm(
		"Quick Patch "+displayName,
		"Apply Patch",
		"Cancel",
		contentBox,
		func(confirm bool) {
			if !confirm {
				return
			}
			patchPath := strings.TrimSpace(fileEntry.Text)
			if patchPath == "" {
				dialog.ShowError(fmt.Errorf("please choose an .xdelta patch file"), mv.window)
				return
			}
			chapter := ""
			if targetSelect != nil {
				chapter = targetSelect.Selected
			}

			go func() {
				err := help.QuickPatchForGame(game, chapter, patchPath, winDataCheck.Checked, forceCheck.Checked, mv.logger.Log)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, mv.window)
						return
					}
					dialog.ShowInformation("Quick Patch", displayName+" was patched successfully!", mv.window)
				})
			}()
		},
		mv.window,
	)

	d.Resize(fyne.NewSize(500, 270))
	d.Show()
}
