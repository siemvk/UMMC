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

func ShowOnboardingWizard(win fyne.Window, a fyne.App, logger *ActivityLogger, game string, onComplete func()) {
	status := help.CheckSystemStatus()

	var setupBtn *widget.Button
	var skipBtn *widget.Button
	var utCheck *widget.Check
	var drCheck *widget.Check

	updateBtnState := func(_ bool) {
		if setupBtn == nil {
			return
		}
		if utCheck.Checked || drCheck.Checked {
			setupBtn.Enable()
		} else {
			setupBtn.Disable()
		}
	}

	utLabel := "Undertale"
	if !status.UndertaleInstalled {
		utLabel = "Undertale (not found)"
	}
	utCheck = widget.NewCheck(utLabel, updateBtnState)
	utCheck.SetChecked(status.UndertaleInstalled)
	if !status.UndertaleInstalled {
		utCheck.Disable()
	}

	drLabel := "Deltarune"
	if !status.DeltaruneInstalled {
		drLabel = "Deltarune (not found)"
	}
	drCheck = widget.NewCheck(drLabel, updateBtnState)
	drCheck.SetChecked(status.DeltaruneInstalled)
	if !status.DeltaruneInstalled {
		drCheck.Disable()
	}

	enableWinCheck := widget.NewCheck("Also enable Windows mods automatically (recommended)", nil)
	enableWinCheck.SetChecked(true)

	progress := widget.NewProgressBarInfinite()
	progress.Hide()
	statusLabel := fixedLabel("Select which game(s) to set up. You can switch games anytime.")

	var d dialog.Dialog

	finish := func() {
		a.Preferences().SetBool("onboarding_completed", true)
		if d != nil {
			d.Hide()
		}
		if onComplete != nil {
			onComplete()
		}
	}

	setupBtn = widget.NewButtonWithIcon("Set Up Automatically", theme.ConfirmIcon(), func() {
		var games []string
		if utCheck.Checked {
			games = append(games, help.GameUndertale)
		}
		if drCheck.Checked {
			games = append(games, help.GameDeltarune)
		}
		if len(games) == 0 {
			return
		}

		setupBtn.Disable()
		skipBtn.Disable()
		utCheck.Disable()
		drCheck.Disable()
		enableWinCheck.Disable()
		progress.Show()
		progress.Start()

		doWin := enableWinCheck.Checked
		a.Preferences().SetString("active_game", games[0])

		go func() {
			var errs []string
			for _, g := range games {
				name := help.GameDisplayName(g)
				fyne.Do(func() { statusLabel.SetText("Setting up " + name + "...") })
				logFn := func(msg string) {
					logger.Log("[" + name + "] " + msg)
					fyne.Do(func() { statusLabel.SetText(name + ": " + msg) })
				}
				var err error
				if doWin {
					err = help.EnsureWindowsBase(g, logFn)
				} else {
					err = help.CreateBackupForGame(g, "", help.GameDefaultVersion(g), true, logFn)
				}
				if err != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", name, err))
				}
			}

			fyne.Do(func() {
				progress.Stop()
				progress.Hide()
				if len(errs) > 0 {
					if status.UndertaleInstalled {
						utCheck.Enable()
					}
					if status.DeltaruneInstalled {
						drCheck.Enable()
					}
					enableWinCheck.Enable()
					skipBtn.Enable()
					updateBtnState(true)
					errMsg := strings.Join(errs, "\n")
					statusLabel.SetText("Setup finished with errors.")
					dialog.ShowError(fmt.Errorf("%s", errMsg), win)
					return
				}
				logger.Log("Automatic setup finished!")
				finish()
			})
		}()
	})
	setupBtn.Importance = widget.HighImportance
	updateBtnState(true)

	skipBtn = widget.NewButton("Skip for Now", func() {
		finish()
	})

	content := container.NewVBox(
		widget.NewLabelWithStyle("Welcome to UMMC", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		wrapMuted("Automatic mod manager for Undertale and Deltarune on macOS. No Steam login needed."),
		widget.NewSeparator(),
		container.NewHBox(utCheck, drCheck),
		enableWinCheck,
		progress,
		statusLabel,
		widget.NewSeparator(),
		container.NewHBox(skipBtn, setupBtn),
	)

	d = dialog.NewCustomWithoutButtons("Quick Setup", content, win)
	d.Resize(fyne.NewSize(520, 320))
	d.Show()
}
