package gui

import (
	"UMMC/help"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func init() {
	enJson := []byte(`{
		"Advanced": "Advanced",
		"Cancel": "Cancel",
		"Confirm": "Confirm",
		"Copy": "Copy",
		"Create Folder": "Create Folder",
		"Cut": "Cut",
		"Enter filename": "Enter filename",
		"Error": "Error",
		"Favourites": "Favourites",
		"File": "File",
		"Folder": "Folder",
		"New Folder": "New Folder",
		"No": "No",
		"OK": "OK",
		"Open": "Open",
		"Paste": "Paste",
		"Quit": "Quit",
		"Redo": "Redo",
		"Save": "Save",
		"Select all": "Select all",
		"Show Hidden Files": "Show Hidden Files",
		"Undo": "Undo",
		"Yes": "Yes"
	}`)
	_ = lang.AddTranslationsForLocale(enJson, fyne.Locale("nl"))
	_ = lang.AddTranslationsForLocale(enJson, fyne.Locale("el"))
}

func wrapMuted(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	l.TextStyle = fyne.TextStyle{Italic: true}
	return l
}

// fixedLabel returns a single-line label that truncates with ellipsis so text changes never resize panes or windows.
func fixedLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Truncation = fyne.TextTruncateEllipsis
	return l
}

func fixedLabelWithStyle(text string, align fyne.TextAlign, style fyne.TextStyle) *widget.Label {
	l := widget.NewLabelWithStyle(text, align, style)
	l.Truncation = fyne.TextTruncateEllipsis
	return l
}

// availableVersionChoices returns formatted dropdown labels (with nickname and "(latest)")
// and a map from label back to the raw clean version ID.
func availableVersionChoices(game string, extra ...string) ([]string, map[string]string) {
	latest := strings.TrimSuffix(help.GameDefaultVersion(game), "-w")
	nicks := help.GetVersionNicknames(game)
	seen := map[string]bool{}
	var labels []string
	rawByLabel := map[string]string{}
	add := func(v string) {
		v = strings.TrimSuffix(strings.TrimSpace(v), "-w")
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		label := help.FormatVersionLabel(v, v == latest, nicks)
		labels = append(labels, label)
		rawByLabel[label] = v
	}
	add(latest)
	for _, v := range extra {
		add(v)
	}
	if backups, err := help.GetBackupsForGame(game); err == nil {
		for _, b := range backups {
			add(b.Version)
		}
	}
	return labels, rawByLabel
}

// StartApp initializes and runs the Fyne graphical interface.
func StartApp() {
	a := app.NewWithID("com.siemvk.UMMC")
	help.UseAPFSClone = a.Preferences().BoolWithFallback("use_apfs_clone", false)
	_, dbStatErr := os.Stat(help.ExpandPath("~/UMMC/ummc.db"))
	freshInstall := os.IsNotExist(dbStatErr)
	activeGame := help.NormalizeGame(a.Preferences().StringWithFallback("active_game", help.GameUndertale))
	w := a.NewWindow("UMMC - " + help.GameDisplayName(activeGame))
	w.SetMaster()
	w.Resize(fyne.NewSize(900, 620))

	statusLabel := fixedLabel("Ready")
	logger := NewActivityLogger(statusLabel)
	logger.Log("UMMC GUI initialized (" + help.GameDisplayName(activeGame) + ").")

	modeBadge := fixedLabel("")
	modeBadge.Alignment = fyne.TextAlignTrailing
	updateModeBadge := func() {
		status := help.CheckSystemStatus()
		var installed, winPatched bool
		if activeGame == help.GameDeltarune {
			installed = status.DeltaruneInstalled
			winPatched = status.DeltaruneWinPatched
		} else {
			installed = status.UndertaleInstalled
			winPatched = status.UndertaleWinPatched
		}
		switch {
		case !installed:
			modeBadge.SetText("Not installed")
		case winPatched:
			modeBadge.SetText("Base: Windows data.win")
		default:
			modeBadge.SetText("Base: macOS original")
		}
	}

	modsView := NewModsView(w, logger, activeGame)
	savesView := NewSavesView(w, logger, activeGame)
	var backupsView *BackupsView
	var toolsView *ToolsView

	refreshAll := func() {
		updateModeBadge()
		modsView.Refresh()
		savesView.Refresh()
		if backupsView != nil {
			backupsView.Refresh()
		}
		if toolsView != nil {
			toolsView.Refresh()
		}
	}

	// Separate Settings window (opened via macOS menu bar or Cmd+,)
	settingsWin := a.NewWindow("UMMC Settings")
	settingsWin.Resize(fyne.NewSize(720, 560))
	settingsWin.SetCloseIntercept(func() { settingsWin.Hide() })

	backupsView = NewBackupsView(w, logger, activeGame, refreshAll)
	toolsView = NewToolsView(settingsWin, a, logger, activeGame, refreshAll)
	settingsWin.SetContent(toolsView.Container())
	updateModeBadge()

	showSettings := func() {
		toolsView.Refresh()
		settingsWin.Show()
		settingsWin.RequestFocus()
	}

	// Separate Activity Log window (opened via macOS menu bar)
	clearLogBtn := widget.NewButtonWithIcon("Clear Logs", theme.DeleteIcon(), func() {
		logger.Clear()
	})
	logContent := container.NewBorder(
		container.NewHBox(widget.NewLabelWithStyle("Activity Log", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), clearLogBtn),
		nil,
		nil,
		nil,
		logger.Widget(),
	)
	logsWin := a.NewWindow("UMMC Activity Log")
	logsWin.Resize(fyne.NewSize(720, 480))
	logsWin.SetContent(logContent)
	logsWin.SetCloseIntercept(func() { logsWin.Hide() })

	showLogs := func() {
		logsWin.Show()
		logsWin.RequestFocus()
	}

	// Native macOS menu bar: Fyne moves "Settings…" into the Apple/App menu.
	settingsItem := fyne.NewMenuItem("Settings…", showSettings)
	settingsItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyComma, Modifier: fyne.KeyModifierSuper}
	logsItem := fyne.NewMenuItem("Show Logs", showLogs)
	fileMenu := fyne.NewMenu("File", settingsItem)
	viewMenu := fyne.NewMenu("View", logsItem)
	w.SetMainMenu(fyne.NewMainMenu(fileMenu, viewMenu))

	// Game Switcher Bar
	var utBtn, drBtn *widget.Button
	setGame := func(game string) {
		activeGame = help.NormalizeGame(game)
		a.Preferences().SetString("active_game", activeGame)
		w.SetTitle("UMMC - " + help.GameDisplayName(activeGame))
		if activeGame == help.GameUndertale {
			utBtn.Importance = widget.HighImportance
			drBtn.Importance = widget.MediumImportance
		} else {
			utBtn.Importance = widget.MediumImportance
			drBtn.Importance = widget.HighImportance
		}
		utBtn.Refresh()
		drBtn.Refresh()
		modsView.SetGame(activeGame)
		savesView.SetGame(activeGame)
		backupsView.SetGame(activeGame)
		toolsView.SetGame(activeGame)
		updateModeBadge()
		logger.Log("Switched active game to " + help.GameDisplayName(activeGame) + ".")
	}
	utBtn = widget.NewButton("Undertale", func() { setGame(help.GameUndertale) })
	drBtn = widget.NewButton("Deltarune", func() { setGame(help.GameDeltarune) })
	if activeGame == help.GameUndertale {
		utBtn.Importance = widget.HighImportance
	} else {
		drBtn.Importance = widget.HighImportance
	}
	gameBar := container.NewBorder(
		nil,
		nil,
		container.NewHBox(
			widget.NewLabelWithStyle("Game:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			utBtn,
			drBtn,
		),
		nil,
		modeBadge,
	)

	// Main App Tabs — only Mods, Saves, Backups.
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon("Mods", theme.FolderIcon(), modsView.Container()),
		container.NewTabItemWithIcon("Saves", theme.DocumentSaveIcon(), savesView.Container()),
		container.NewTabItemWithIcon("Backups", theme.StorageIcon(), backupsView.Container()),
	)

	tabs.OnSelected = func(tab *container.TabItem) {
		updateModeBadge()
		switch tab.Text {
		case "Mods":
			modsView.Refresh()
		case "Saves":
			savesView.Refresh()
		case "Backups":
			backupsView.Refresh()
		}
	}

	// Bottom bar with status text
	statusBar := container.NewBorder(
		nil,
		nil,
		widget.NewLabelWithStyle("Status:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		nil,
		statusLabel,
	)

	mainLayout := container.NewBorder(
		container.NewVBox(container.NewPadded(gameBar), widget.NewSeparator()),
		container.NewVBox(widget.NewSeparator(), statusBar),
		nil,
		nil,
		tabs,
	)

	w.SetContent(mainLayout)

	// Window-wide drag & drop: accepts mod folders, .zip archives, and .xdelta/.patch files.
	w.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		var paths []string
		for _, u := range uris {
			if u != nil && u.Path() != "" {
				paths = append(paths, u.Path())
			}
		}
		if len(paths) == 0 {
			return
		}
		tabs.SelectIndex(0)
		modsView.HandleDroppedPaths(paths)
	})

	// Show Quick Setup on first launch, after Reset, or when ~/UMMC/ummc.db does not exist yet.
	needsSetup := freshInstall || !a.Preferences().BoolWithFallback("onboarding_completed", false)
	w.Show()
	if needsSetup {
		ShowOnboardingWizard(w, a, logger, activeGame, func() {
			setGame(a.Preferences().StringWithFallback("active_game", activeGame))
			refreshAll()
		})
	}
	a.Run()
}
