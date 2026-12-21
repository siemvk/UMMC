package gui

import (
	"UMMC/help"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type ToolsView struct {
	window       fyne.Window
	app          fyne.App
	logger       *ActivityLogger
	game         string
	container    *fyne.Container
	onRefreshAll func()

	// Status widgets
	gameStatusLabel        *widget.Label
	deltaruneStatusLabel   *widget.Label
	winDataLabel           *widget.Label
	xdeltaLabel            *widget.Label
	steamcmdLabel          *widget.Label
	butterscotchLabel      *widget.Label
	usernameEntry          *widget.Entry
	downloadTermBtn        *widget.Button
	butterscotchArchSelect *widget.Select
	bsProgress             *widget.ProgressBarInfinite
	bsDownloadBtn          *widget.Button
}

func NewToolsView(win fyne.Window, a fyne.App, logger *ActivityLogger, game string, onRefreshAll func()) *ToolsView {
	tv := &ToolsView{
		window:       win,
		app:          a,
		logger:       logger,
		game:         help.NormalizeGame(game),
		onRefreshAll: onRefreshAll,
	}

	tv.buildUI()
	tv.Refresh()
	return tv
}

func (tv *ToolsView) SetGame(game string) {
	tv.game = help.NormalizeGame(game)
	tv.Refresh()
}

func (tv *ToolsView) Container() *fyne.Container {
	return tv.container
}

func (tv *ToolsView) buildUI() {
	// 1. Diagnostics Card
	tv.gameStatusLabel = fixedLabel("Checking...")
	tv.deltaruneStatusLabel = fixedLabel("Checking...")
	tv.winDataLabel = fixedLabel("Checking...")
	tv.xdeltaLabel = fixedLabel("Checking...")
	tv.steamcmdLabel = fixedLabel("Checking...")
	tv.butterscotchLabel = fixedLabel("Checking...")

	statusRefreshBtn := widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), func() {
		tv.Refresh()
	})
	onboardingBtn := widget.NewButtonWithIcon("Run Setup Guide", theme.HelpIcon(), func() {
		ShowOnboardingWizard(tv.window, tv.app, tv.logger, tv.game, tv.onRefreshAll)
	})

	statusCard := widget.NewCard(
		"Diagnostics",
		"Installed apps, tools, and active Windows data status",
		container.NewVBox(
			widget.NewForm(
				widget.NewFormItem("Undertale", tv.gameStatusLabel),
				widget.NewFormItem("Deltarune", tv.deltaruneStatusLabel),
				widget.NewFormItem("Windows data.win", tv.winDataLabel),
				widget.NewFormItem("xdelta3", tv.xdeltaLabel),
				widget.NewFormItem("Butterscotch", tv.butterscotchLabel),
				widget.NewFormItem("SteamCMD", tv.steamcmdLabel),
			),
			container.NewHBox(statusRefreshBtn, onboardingBtn),
		),
	)

	// 2. Storage (Experimental APFS clone toggle)
	cloneCheck := widget.NewCheck("Use APFS Copy-on-Write clones for backups & copies (experimental)", func(checked bool) {
		help.UseAPFSClone = checked
		tv.app.Preferences().SetBool("use_apfs_clone", checked)
	})
	cloneCheck.SetChecked(tv.app.Preferences().BoolWithFallback("use_apfs_clone", false))

	storageCard := widget.NewCard(
		"Storage",
		"Shares unchanged game assets across backups on APFS volumes while keeping every copy isolated",
		cloneCheck,
	)

	// 3. Folder Shortcuts
	openGameBtn := widget.NewButtonWithIcon("Game Folder", theme.FolderIcon(), func() {
		_ = help.OpenFolder(help.GameDirPath(tv.game))
	})
	openModsBtn := widget.NewButtonWithIcon("Mods", theme.FolderIcon(), func() {
		_ = help.OpenFolder(help.ModsBaseDir(tv.game))
	})
	openSavesBtn := widget.NewButtonWithIcon("Saves", theme.FolderIcon(), func() {
		_ = help.OpenFolder(help.GameSaveDir(tv.game))
	})
	openBackupsBtn := widget.NewButtonWithIcon("Backups", theme.FolderIcon(), func() {
		_ = help.OpenFolder(help.DefaultBackupsDir)
	})
	openUmmcBtn := widget.NewButtonWithIcon("UMMC Home", theme.HomeIcon(), func() {
		_ = help.OpenFolder("~/UMMC")
	})

	shortcutsCard := widget.NewCard(
		"Folders",
		"Quickly open local directories for the active game in Finder",
		container.NewHBox(openGameBtn, openModsBtn, openSavesBtn, openBackupsBtn, openUmmcBtn),
	)

	// 3. Optional Butterscotch Runner Card
	tv.butterscotchArchSelect = widget.NewSelect([]string{
		"Auto-detect (Recommended)",
		"Apple Silicon (arm64)",
		"Intel (x86_64)",
	}, nil)
	tv.butterscotchArchSelect.SetSelected("Auto-detect (Recommended)")

	tv.bsProgress = widget.NewProgressBarInfinite()
	tv.bsProgress.Hide()

	tv.bsDownloadBtn = widget.NewButtonWithIcon("Download Butterscotch", theme.DownloadIcon(), func() {
		tv.downloadButterscotch()
	})

	openButterscotchBtn := widget.NewButtonWithIcon("Open Runtime Folder", theme.FolderIcon(), func() {
		_ = help.OpenFolder(help.DefaultButterscotchDir)
	})

	butterscotchCard := widget.NewCard(
		"Optional: Butterscotch Runner",
		"Experimental open-source native GameMaker runner for macOS",
		container.NewVBox(
			wrapMuted("Only needed for mods that explicitly require the Butterscotch runner."),
			widget.NewForm(widget.NewFormItem("Architecture", tv.butterscotchArchSelect)),
			tv.bsProgress,
			container.NewHBox(tv.bsDownloadBtn, openButterscotchBtn),
		),
	)

	// 4. Optional SteamCMD Fallback Card
	tv.usernameEntry = widget.NewEntry()
	tv.usernameEntry.SetPlaceHolder("Steam username (optional)")

	tv.downloadTermBtn = widget.NewButtonWithIcon("Open SteamCMD in Terminal", theme.ComputerIcon(), func() {
		tv.downloadInTerminal()
	})

	steamcmdCard := widget.NewCard(
		"Fallback: SteamCMD Depot Download",
		"You normally don't need this — use the Backups tab to enable Windows mods via patches instead.",
		container.NewVBox(
			widget.NewForm(widget.NewFormItem("Steam Username", tv.usernameEntry)),
			tv.downloadTermBtn,
		),
	)

	// 5. Danger Zone
	nukeBtn := widget.NewButtonWithIcon("Reset All UMMC Data…", theme.DeleteIcon(), func() {
		tv.showNukeDialog()
	})
	nukeBtn.Importance = widget.DangerImportance

	dangerCard := widget.NewCard(
		"Danger Zone",
		"Delete all mods, backups, saved data.win files, and the UMMC database",
		nukeBtn,
	)

	content := container.NewVBox(
		statusCard,
		storageCard,
		shortcutsCard,
		butterscotchCard,
		steamcmdCard,
		dangerCard,
	)

	tv.container = container.NewBorder(nil, nil, nil, nil, container.NewVScroll(container.NewPadded(content)))
}

func (tv *ToolsView) Refresh() {
	status := help.CheckSystemStatus()
	displayName := help.GameDisplayName(tv.game)

	if status.UndertaleInstalled {
		mode := "macOS original"
		if status.UndertaleWinPatched {
			mode = "Windows data injected"
		}
		tv.gameStatusLabel.SetText(fmt.Sprintf("%s  •  %s", mode, status.UndertaleAppPath))
	} else {
		tv.gameStatusLabel.SetText("Not found")
	}

	if status.DeltaruneInstalled {
		mode := "macOS original"
		if status.DeltaruneWinPatched {
			mode = "Windows data injected"
		}
		tv.deltaruneStatusLabel.SetText(fmt.Sprintf("%s  •  %s", mode, status.DeltaruneAppPath))
	} else {
		tv.deltaruneStatusLabel.SetText("Not found")
	}

	if winPath, exists := help.GameWinDataExists(tv.game); exists {
		tv.winDataLabel.SetText(fmt.Sprintf("%s ready  •  %s", displayName, winPath))
	} else {
		tv.winDataLabel.SetText(fmt.Sprintf("%s missing  •  use Backups tab to enable Windows mods", displayName))
	}

	if status.XdeltaAvailable {
		tv.xdeltaLabel.SetText(fmt.Sprintf("Installed  •  %s", status.XdeltaPath))
	} else {
		tv.xdeltaLabel.SetText("Missing  •  run: brew install xdelta")
	}

	if status.SteamcmdAvailable {
		tv.steamcmdLabel.SetText(fmt.Sprintf("Installed  •  %s", status.SteamcmdPath))
		if tv.downloadTermBtn != nil {
			tv.downloadTermBtn.Enable()
		}
	} else {
		tv.steamcmdLabel.SetText("Not installed (optional)")
		if tv.downloadTermBtn != nil {
			tv.downloadTermBtn.Disable()
		}
	}

	if status.ButterscotchAvailable {
		tv.butterscotchLabel.SetText(fmt.Sprintf("Installed  •  %s", status.ButterscotchPath))
	} else {
		tv.butterscotchLabel.SetText("Not installed (optional)")
	}
}

func (tv *ToolsView) downloadButterscotch() {
	arch := "auto"
	if tv.butterscotchArchSelect != nil {
		switch tv.butterscotchArchSelect.Selected {
		case "Apple Silicon (arm64)":
			arch = "arm64"
		case "Intel (x86_64)":
			arch = "x86_64"
		}
	}

	tv.bsDownloadBtn.Disable()
	tv.bsProgress.Show()
	tv.bsProgress.Start()
	tv.logger.Log(fmt.Sprintf("Downloading Butterscotch runtime (%s)...", arch))

	go func() {
		dest, err := help.DownloadButterscotchRuntime(arch, "", "", tv.logger.Log)
		fyne.Do(func() {
			tv.bsProgress.Stop()
			tv.bsProgress.Hide()
			tv.bsDownloadBtn.Enable()
			if err != nil {
				dialog.ShowError(err, tv.window)
				return
			}
			tv.Refresh()
			dialog.ShowInformation("Download Complete", fmt.Sprintf("Butterscotch runner installed at:\n%s", dest), tv.window)
		})
	}()
}

func (tv *ToolsView) downloadInTerminal() {
	username := strings.TrimSpace(tv.usernameEntry.Text)
	tv.logger.Log("Opening interactive SteamCMD session in Terminal.app...")
	if err := help.LaunchSteamCMDInTerminal(username); err != nil {
		dialog.ShowError(err, tv.window)
	}
}

func (tv *ToolsView) showNukeDialog() {
	deleteGameFilesCheck := widget.NewCheck("Also delete UNDERTALE.app from Steam folder", nil)

	customContent := container.NewVBox(
		widget.NewLabelWithStyle("This action cannot be undone.", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("Permanently deletes:\n• All mods in ~/UMMC/mods\n• All backups in ~/UMMC/Backup\n• All Windows data.win files in ~/UMMC/windows\n• The UMMC SQLite database"),
		deleteGameFilesCheck,
	)

	d := dialog.NewCustomConfirm(
		"Reset All UMMC Data",
		"Delete Everything",
		"Cancel",
		customContent,
		func(confirm bool) {
			if !confirm {
				return
			}
			deleteGame := deleteGameFilesCheck.Checked
			tv.logger.Log("Starting complete data reset...")
			go func() {
				err := help.NukeAllDataAction(deleteGame, tv.logger.Log)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, tv.window)
						return
					}
					tv.app.Preferences().SetBool("onboarding_completed", false)
					if tv.onRefreshAll != nil {
						tv.onRefreshAll()
					}
					dialog.ShowInformation("Reset Complete", "All UMMC data has been cleared. Quick Setup will run on next launch.", tv.window)
				})
			}()
		},
		tv.window,
	)

	d.Resize(fyne.NewSize(520, 260))
	d.Show()
}
