package gui

import (
	"UMMC/help"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type BackupsView struct {
	window       fyne.Window
	logger       *ActivityLogger
	game         string
	container    *fyne.Container
	onRefreshAll func()
	headerText   *widget.Label
	backupList   *widget.List
	backups      []help.BackupRecord
	selectedID   int
	busy         bool

	// Base / quick-action bar (replaces Overview tab)
	modeLabel    *widget.Label
	playBtn      *widget.Button
	openGameBtn  *widget.Button
	primaryBtn   *widget.Button
	secondaryBtn *widget.Button
	progressBar  *widget.ProgressBarInfinite
	feedbackText *widget.Label
	isWinPatched bool
	hasClean     bool

	// Details widgets
	versionLabel *widget.Label
	idLabel      *widget.Label
	dateLabel    *widget.Label
	pathLabel    *widget.Label
	restoreBtn   *widget.Button
	nicknameBtn  *widget.Button
	deleteBtn    *widget.Button
	nicknames    map[string]string
	latestVer    string
}

func NewBackupsView(win fyne.Window, logger *ActivityLogger, game string, onRefreshAll func()) *BackupsView {
	bv := &BackupsView{
		window:       win,
		logger:       logger,
		game:         help.NormalizeGame(game),
		selectedID:   -1,
		onRefreshAll: onRefreshAll,
	}

	bv.buildUI()
	bv.Refresh()
	return bv
}

func (bv *BackupsView) SetGame(game string) {
	bv.game = help.NormalizeGame(game)
	bv.selectedID = -1
	if bv.headerText != nil {
		bv.headerText.SetText(help.GameDisplayName(bv.game) + " Backups")
	}
	if bv.feedbackText != nil {
		bv.feedbackText.SetText("")
	}
	bv.Refresh()
}

func (bv *BackupsView) Container() *fyne.Container {
	return bv.container
}

func (bv *BackupsView) buildUI() {
	// Compact base & quick actions bar (replaces the old Overview tab)
	bv.modeLabel = fixedLabel("Checking...")
	bv.playBtn = widget.NewButtonWithIcon("Play Game", theme.MediaPlayIcon(), func() {
		game := bv.game
		name := help.GameDisplayName(game)
		bv.runTask("Launching "+name+"...", func() error {
			return help.LaunchGame(game, bv.logger.Log)
		}, name+" launched.")
	})
	bv.openGameBtn = widget.NewButtonWithIcon("Open Folder", theme.FolderOpenIcon(), func() {
		_ = help.OpenFolder(help.GameDirPath(bv.game))
	})

	bv.primaryBtn = widget.NewButtonWithIcon("Enable Windows Mods", theme.ConfirmIcon(), func() {
		if bv.isWinPatched {
			bv.switchToMacOS()
		} else {
			bv.enableWindowsMods()
		}
	})
	bv.primaryBtn.Importance = widget.HighImportance

	bv.secondaryBtn = widget.NewButtonWithIcon("Import data.win…", theme.FolderOpenIcon(), func() {
		if bv.isWinPatched {
			bv.updatePatches()
		} else {
			bv.importWinData()
		}
	})

	bv.progressBar = widget.NewProgressBarInfinite()
	bv.progressBar.Hide()
	bv.feedbackText = fixedLabel("")

	topBar := container.NewVBox(
		container.NewBorder(
			nil,
			nil,
			nil,
			container.NewHBox(bv.primaryBtn, bv.secondaryBtn, bv.playBtn, bv.openGameBtn),
			bv.modeLabel,
		),
		bv.progressBar,
		bv.feedbackText,
		widget.NewSeparator(),
	)

	bv.backupList = widget.NewList(
		func() int {
			return len(bv.backups)
		},
		func() fyne.CanvasObject {
			return container.NewBorder(
				nil,
				nil,
				widget.NewIcon(theme.StorageIcon()),
				nil,
				fixedLabel("Version"),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(bv.backups) {
				return
			}
			b := bv.backups[id]
			box := obj.(*fyne.Container)
			label := box.Objects[0].(*widget.Label)
			label.SetText(bv.formatRow(b))
		},
	)

	bv.backupList.OnSelected = func(id widget.ListItemID) {
		if id >= 0 && id < len(bv.backups) {
			bv.selectedID = bv.backups[id].ID
			bv.showBackupDetails(bv.backups[id])
		}
	}

	// Details Pane
	bv.versionLabel = fixedLabelWithStyle("-", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	bv.idLabel = fixedLabel("-")
	bv.dateLabel = fixedLabel("-")
	bv.pathLabel = fixedLabel("-")

	bv.restoreBtn = widget.NewButtonWithIcon("Restore", theme.HistoryIcon(), func() {
		bv.restoreSelectedBackup()
	})
	bv.restoreBtn.Importance = widget.HighImportance
	bv.restoreBtn.Disable()

	bv.nicknameBtn = widget.NewButtonWithIcon("Nickname", theme.DocumentCreateIcon(), func() {
		bv.showNicknameDialog()
	})
	bv.nicknameBtn.Disable()

	bv.deleteBtn = widget.NewButtonWithIcon("Delete", theme.DeleteIcon(), func() {
		bv.deleteSelectedBackup()
	})
	bv.deleteBtn.Importance = widget.DangerImportance
	bv.deleteBtn.Disable()

	detailsForm := widget.NewForm(
		widget.NewFormItem("Version:", bv.versionLabel),
		widget.NewFormItem("Database ID:", bv.idLabel),
		widget.NewFormItem("Created At:", bv.dateLabel),
		widget.NewFormItem("Backup Path:", bv.pathLabel),
	)

	actionButtons := container.NewGridWithColumns(3,
		bv.restoreBtn,
		bv.nicknameBtn,
		bv.deleteBtn,
	)

	detailsCard := widget.NewCard("Backup Details", "", container.NewBorder(
		nil,
		actionButtons,
		nil,
		nil,
		container.NewVScroll(detailsForm),
	))

	// Header & Actions - Single Row
	createBtn := widget.NewButtonWithIcon("Create", theme.ContentAddIcon(), func() {
		bv.showCreateBackupDialog()
	})
	patchesBtn := widget.NewButtonWithIcon("Patches…", theme.DownloadIcon(), func() {
		bv.showPatchVersionDialog()
	})
	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		bv.Refresh()
	})

	bv.headerText = fixedLabelWithStyle(help.GameDisplayName(bv.game)+" Backups", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	topHeader := container.NewBorder(
		nil,
		nil,
		nil,
		container.NewHBox(createBtn, patchesBtn, refreshBtn),
		bv.headerText,
	)

	leftPane := container.NewBorder(
		container.NewVBox(
			topHeader,
			wrapMuted("Restore any snapshot with one click. Windows backups are labeled automatically."),
			widget.NewSeparator(),
		),
		nil,
		nil,
		nil,
		bv.backupList,
	)

	split := container.NewHSplit(leftPane, detailsCard)
	split.SetOffset(0.55)

	bv.container = container.NewBorder(container.NewPadded(topBar), nil, nil, nil, split)
}

func (bv *BackupsView) setBusy(busy bool, msg string) {
	bv.busy = busy
	if busy {
		bv.progressBar.Show()
		bv.progressBar.Start()
		bv.feedbackText.SetText(msg)
		bv.primaryBtn.Disable()
		bv.secondaryBtn.Disable()
		bv.playBtn.Disable()
	} else {
		bv.progressBar.Stop()
		bv.progressBar.Hide()
		if msg != "" {
			bv.feedbackText.SetText(msg)
		}
		bv.Refresh()
	}
}

func (bv *BackupsView) runTask(startMsg string, fn func() error, successMsg string) {
	bv.setBusy(true, startMsg)
	go func() {
		err := fn()
		fyne.Do(func() {
			if err != nil {
				bv.setBusy(false, "Error: "+err.Error())
				dialog.ShowError(err, bv.window)
				return
			}
			bv.setBusy(false, successMsg)
			if bv.onRefreshAll != nil {
				bv.onRefreshAll()
			}
		})
	}()
}

func (bv *BackupsView) Refresh() {
	game := bv.game
	status := help.CheckSystemStatus()

	var installed bool
	if game == help.GameDeltarune {
		installed = status.DeltaruneInstalled
		bv.isWinPatched = status.DeltaruneWinPatched
	} else {
		installed = status.UndertaleInstalled
		bv.isWinPatched = status.UndertaleWinPatched
	}

	backups, err := help.GetBackupsForGame(game)
	if err != nil {
		bv.logger.Log(fmt.Sprintf("Failed to load backups: %v", err))
		return
	}
	bv.nicknames = help.GetVersionNicknames(game)
	bv.latestVer = strings.TrimSuffix(help.GameDefaultVersion(game), "-w")
	bv.backups = backups
	bv.backupList.Refresh()

	bv.hasClean = false
	for _, b := range backups {
		if !strings.HasSuffix(b.Version, "-w") {
			bv.hasClean = true
			break
		}
	}

	if !installed {
		bv.modeLabel.SetText(help.GameAppName(game) + " not found")
	} else if bv.isWinPatched {
		bv.modeLabel.SetText("Active: Windows data.win")
	} else {
		bv.modeLabel.SetText("Active: Original macOS")
	}

	if bv.isWinPatched {
		bv.primaryBtn.SetText("Switch to macOS")
		bv.primaryBtn.SetIcon(theme.HistoryIcon())
		bv.secondaryBtn.SetText("Update Patches")
		bv.secondaryBtn.SetIcon(theme.DownloadIcon())
	} else {
		bv.primaryBtn.SetText("Enable Windows Mods")
		bv.primaryBtn.SetIcon(theme.ConfirmIcon())
		bv.secondaryBtn.SetText("Import data.win…")
		bv.secondaryBtn.SetIcon(theme.FolderOpenIcon())
	}

	if !bv.busy {
		if installed {
			bv.playBtn.Enable()
		} else {
			bv.playBtn.Disable()
		}

		if bv.isWinPatched {
			if installed && bv.hasClean {
				bv.primaryBtn.Enable()
			} else {
				bv.primaryBtn.Disable()
			}
			if installed && status.XdeltaAvailable {
				bv.secondaryBtn.Enable()
			} else {
				bv.secondaryBtn.Disable()
			}
		} else {
			_, hasWin := help.GameWinDataExists(game)
			if installed && (hasWin || status.XdeltaAvailable) {
				bv.primaryBtn.Enable()
			} else {
				bv.primaryBtn.Disable()
			}
			bv.secondaryBtn.Enable()
		}
	}

	if len(bv.backups) == 0 {
		bv.selectedID = -1
		bv.versionLabel.SetText("No backups yet")
		bv.idLabel.SetText("-")
		bv.dateLabel.SetText("-")
		bv.pathLabel.SetText("Click 'Enable Windows Mods' above or 'Create Backup' to save a clean copy.")
		bv.restoreBtn.Disable()
		bv.nicknameBtn.Disable()
		bv.deleteBtn.Disable()
	} else {
		selectedIdx := 0
		if bv.selectedID != -1 {
			for i, b := range bv.backups {
				if b.ID == bv.selectedID {
					selectedIdx = i
					break
				}
			}
		}
		bv.selectedID = bv.backups[selectedIdx].ID
		bv.backupList.Select(selectedIdx)
		bv.showBackupDetails(bv.backups[selectedIdx])
	}
}

func (bv *BackupsView) enableWindowsMods() {
	game := bv.game
	displayName := help.GameDisplayName(game)
	bv.runTask(
		fmt.Sprintf("Setting up %s for Windows mods...", displayName),
		func() error {
			return help.EnsureWindowsBase(game, func(msg string) {
				bv.logger.Log(msg)
				fyne.Do(func() {
					bv.feedbackText.SetText(msg)
				})
			})
		},
		fmt.Sprintf("%s is ready for Windows mods!", displayName),
	)
}

func (bv *BackupsView) switchToMacOS() {
	game := bv.game
	displayName := help.GameDisplayName(game)
	bv.runTask(
		fmt.Sprintf("Restoring original macOS %s...", displayName),
		func() error {
			return help.RestoreCleanBackup(game, bv.logger.Log)
		},
		fmt.Sprintf("Switched back to clean macOS %s.", displayName),
	)
}

func (bv *BackupsView) updatePatches() {
	bv.showPatchVersionDialog()
}

func (bv *BackupsView) showPatchVersionDialog() {
	game := bv.game
	displayName := help.GameDisplayName(game)
	bv.setBusy(true, "Loading available patch versions...")

	go func() {
		builds, err := help.ListAvailablePatchBuilds(game)
		fyne.Do(func() {
			bv.setBusy(false, "")
			if err != nil {
				dialog.ShowError(err, bv.window)
				return
			}
			nicks := help.GetVersionNicknames(game)
			rawByLabel := map[string]string{}
			var labels []string
			for _, b := range builds {
				label := help.FormatVersionLabel(b.BuildID, b.IsLatest, nicks)
				if len(b.UpdatedAt) >= 10 {
					label = label + "  •  " + b.UpdatedAt[:10]
				}
				labels = append(labels, label)
				rawByLabel[label] = b.BuildID
			}
			sel := widget.NewSelect(labels, nil)
			sel.SetSelected(labels[0])

			d := dialog.NewCustomConfirm(
				displayName+" Patch Versions",
				"Download & Apply",
				"Cancel",
				container.NewVBox(
					wrapMuted("Pick the latest or an older Steam build patch from storage.siemvk.nl/patches."),
					widget.NewForm(widget.NewFormItem("Build:", sel)),
				),
				func(confirm bool) {
					if !confirm {
						return
					}
					buildID := rawByLabel[sel.Selected]
					if buildID == "" {
						return
					}
					bv.runTask(
						fmt.Sprintf("Downloading %s patch (build %s)...", displayName, buildID),
						func() error {
							if game == help.GameDeltarune {
								if _, err := help.DownloadDeltarunePatchesAction("", buildID, bv.logger.Log); err != nil {
									return err
								}
							} else {
								if _, err := help.DownloadWindowsPatchAction("", buildID, bv.logger.Log); err != nil {
									return err
								}
							}
							return help.InjectWindowsDataForGame(game, "", "", bv.logger.Log)
						},
						fmt.Sprintf("Applied %s Windows patch (build %s).", displayName, buildID),
					)
				},
				bv.window,
			)
			d.Resize(fyne.NewSize(520, 220))
			d.Show()
		})
	}()
}

func (bv *BackupsView) showNicknameDialog() {
	b := bv.getSelectedBackup()
	if b == nil {
		return
	}
	game := bv.game
	cleanVer := strings.TrimSuffix(b.Version, "-w")
	entry := widget.NewEntry()
	entry.SetPlaceHolder("e.g. 1.08, Ch 1-4, Speedrun")
	entry.SetText(bv.nicknames[cleanVer])

	d := dialog.NewCustomConfirm(
		"Version Nickname",
		"Save",
		"Cancel",
		container.NewVBox(
			fixedLabel(fmt.Sprintf("Set a nickname for %s version %s (leave blank to clear):", help.GameDisplayName(game), cleanVer)),
			entry,
		),
		func(confirm bool) {
			if !confirm {
				return
			}
			if err := help.SetVersionNickname(game, cleanVer, entry.Text); err != nil {
				dialog.ShowError(err, bv.window)
				return
			}
			bv.Refresh()
			if bv.onRefreshAll != nil {
				bv.onRefreshAll()
			}
		},
		bv.window,
	)
	d.Resize(fyne.NewSize(460, 180))
	d.Show()
}

func (bv *BackupsView) importWinData() {
	game := bv.game
	displayName := help.GameDisplayName(game)
	fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil || reader == nil {
			return
		}
		srcPath := reader.URI().Path()
		reader.Close()
		dstPath := help.GameWinDataPath(game)
		bv.runTask(
			"Importing and activating data.win...",
			func() error {
				if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
					return err
				}
				if err := help.CopyFile(srcPath, dstPath, true); err != nil {
					return err
				}
				return help.EnsureWindowsBase(game, bv.logger.Log)
			},
			fmt.Sprintf("Imported data.win and enabled Windows mods for %s.", displayName),
		)
	}, bv.window)
	fd.SetFilter(storage.NewExtensionFileFilter([]string{".win"}))
	fd.Show()
}

func (bv *BackupsView) showBackupDetails(b help.BackupRecord) {
	bv.versionLabel.SetText(help.FormatVersionLabel(b.Version, strings.TrimSuffix(b.Version, "-w") == bv.latestVer, bv.nicknames))
	bv.idLabel.SetText(fmt.Sprintf("%d", b.ID))
	bv.dateLabel.SetText(b.CreatedAt.Local().Format("2006-01-02 15:04:05"))
	bv.pathLabel.SetText(b.BackupPath)

	bv.restoreBtn.Enable()
	bv.nicknameBtn.Enable()
	bv.deleteBtn.Enable()
}

func (bv *BackupsView) getSelectedBackup() *help.BackupRecord {
	for _, b := range bv.backups {
		if b.ID == bv.selectedID {
			return &b
		}
	}
	return nil
}

func (bv *BackupsView) restoreSelectedBackup() {
	b := bv.getSelectedBackup()
	if b == nil {
		return
	}

	game := bv.game
	displayName := help.GameDisplayName(game)
	dialog.ShowConfirm(
		"Restore Backup",
		fmt.Sprintf("Restore %s backup version '%s'? This will overwrite the current game files in your %s installation.", displayName, b.Version, displayName),
		func(confirm bool) {
			if !confirm {
				return
			}
			bv.runTask(
				fmt.Sprintf("Restoring %s backup '%s'...", displayName, b.Version),
				func() error {
					return help.RestoreBackupForGame(game, fmt.Sprintf("%d", b.ID), "", true, bv.logger.Log)
				},
				fmt.Sprintf("%s version '%s' restored.", displayName, b.Version),
			)
		},
		bv.window,
	)
}

func (bv *BackupsView) deleteSelectedBackup() {
	b := bv.getSelectedBackup()
	if b == nil {
		return
	}

	dialog.ShowConfirm(
		"Delete Backup",
		fmt.Sprintf("Are you sure you want to delete backup '%s'? This will remove the backup files from disk.", b.Version),
		func(confirm bool) {
			if !confirm {
				return
			}
			go func() {
				if err := help.RemoveBackupAction(fmt.Sprintf("%d", b.ID), bv.logger.Log); err != nil {
					fyne.Do(func() { dialog.ShowError(err, bv.window) })
					return
				}
				fyne.Do(func() {
					bv.Refresh()
					if bv.onRefreshAll != nil {
						bv.onRefreshAll()
					}
				})
			}()
		},
		bv.window,
	)
}

func (bv *BackupsView) showCreateBackupDialog() {
	game := bv.game
	displayName := help.GameDisplayName(game)
	defaultVer := help.GameDefaultVersion(game)

	pathEntry := widget.NewEntry()
	pathEntry.SetText(help.GameAppPath(game))

	versionLabels, rawByLabel := availableVersionChoices(game)
	versionSelect := widget.NewSelect(versionLabels, nil)
	versionSelect.SetSelected(versionLabels[0])

	forceCheck := widget.NewCheck("Force overwrite existing backup if already present", nil)

	form := widget.NewForm(
		widget.NewFormItem(displayName+" App Path:", pathEntry),
		widget.NewFormItem("Version:", versionSelect),
		widget.NewFormItem("", forceCheck),
	)

	d := dialog.NewCustomConfirm(
		"Create "+displayName+" Backup",
		"Create Backup",
		"Cancel",
		container.NewVBox(
			widget.NewLabel(fmt.Sprintf("Back up your current %s installation:", displayName)),
			form,
		),
		func(confirm bool) {
			if !confirm {
				return
			}
			gamePath := strings.TrimSpace(pathEntry.Text)
			version := rawByLabel[versionSelect.Selected]
			if version == "" {
				version = defaultVer
			}

			bv.runTask(
				fmt.Sprintf("Creating %s backup '%s'...", displayName, version),
				func() error {
					return help.CreateBackupForGame(game, gamePath, version, forceCheck.Checked, bv.logger.Log)
				},
				fmt.Sprintf("%s backup '%s' created.", displayName, version),
			)
		},
		bv.window,
	)

	d.Resize(fyne.NewSize(520, 260))
	d.Show()
}

func (bv *BackupsView) formatRow(b help.BackupRecord) string {
	kind := "macOS base"
	if strings.HasSuffix(b.Version, "-w") {
		kind = "Windows base"
	}
	label := help.FormatVersionLabel(b.Version, strings.TrimSuffix(b.Version, "-w") == bv.latestVer, bv.nicknames)
	return fmt.Sprintf("%s  •  %s  •  %s", label, kind, b.CreatedAt.Local().Format("2006-01-02 15:04"))
}
