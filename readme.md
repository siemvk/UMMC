# UMMC

UMMC is a simple macOS mod manager for **Undertale** and **Deltarune**. It handles backups, saves, Windows `data.win` conversion patches, and 1-click mod launching.

## Features
- Graphical User Interface (Fyne GUI) with 3 focused tabs: **Mods**, **Saves**, and **Backups**
- Separate native **Settings** (`Cmd+,`) and **Activity Log** (`View → Show Logs`) windows in the macOS menu bar
- Support for both **Undertale** and **Deltarune** with isolated mods, saves, and backups
- Automatic **macOS → Windows conversion patches** from `storage.siemvk.nl/patches` (no Steam login required; older builds selectable via **Patches…**)
- **Quick Setup** on first launch (set up Undertale, Deltarune, or both in one click)
- **Drag-and-drop** mod installation (folders, `.zip` archives, and `.xdelta`/`.patch` files)
- **Steam build ID** version tracking with `(latest)` tags and custom **version nicknames**
- Optional **APFS Copy-on-Write clone** toggle in Settings → Storage (shares unchanged asset blocks across backups)
- Automatic save handling when switching mods and launching games

## Installing
Just put `UMMC.app` in your Applications folder, or don't idc.

## Usage

### UMMC.app
Just open it!

### Graphical Interface (GUI)
To start the GUI, run:
```bash
./UMMC gui
```
*(Or simply run `./UMMC` / double-click the binary)*

- **Mods**: Drag and drop a mod folder, `.zip`, or `.xdelta` onto the window (or click **Add**), then click **Play**. Windows base setup, backups, and saves are handled automatically.
- **Saves**: Snapshot, load, copy, or filter save profiles per game.
- **Backups**: Switch between macOS original and Windows `data.win` bases, create/restore snapshots, download latest or older patches (**Patches…**), import a custom `data.win`, and set version **Nicknames**.
- **Settings** (`Cmd+,`): Diagnostics, experimental APFS clone toggle, folder shortcuts, optional Butterscotch runner, optional SteamCMD fallback, and reset.
- **Activity Log** (`View → Show Logs`): Live log output in a separate window.

### Command Line Interface (CLI)

Make an initial backup of your clean macOS game files (defaults to your installed Steam build ID):
```bash
UMMC backup create
```
To specify a custom version label:
```bash
UMMC backup create --version <version>
```

Generate Windows `data.win` from your macOS game using the conversion patch server (no Steam login needed):
```bash
UMMC download-win                  # Undertale
UMMC download-win -g deltarune     # Deltarune (launcher + installed chapters)
```
Optional flags:
- `--build <id>` — fetch a specific Steam build ID from the patch manifest
- `--source <path>` — use a custom `game.ios` (Undertale) or `DELTARUNE.app` (Deltarune)
- `--steamcmd -u <username>` — fallback to downloading the full Windows depot via SteamCMD

## Building from source

You have to build UMMC from source, as I am not emotionally ready to try and get it on homebrew.
```bash
go mod download
go build -o UMMC .
```
Or package `UMMC.app`:
```bash
./package.sh --native
```
The non-Go dependencies UMMC needs are:
- [go](https://go.dev/doc/install) (for building UMMC) `brew install go`
- [xdelta3](https://github.com/jmacd/xdelta) (for patching game files, needed for modding) `brew install xdelta`
- [steamcmd](https://developer.valvesoftware.com/wiki/SteamCMD) *(optional fallback only)* `brew install steamcmd`

## Mods confirmed to work with UMMC on macOS

### Undertale
- [C!UNDERTALE - REDUX UPDATE](https://gamebanana.com/mods/601488)
- [Undertale - Just have fun](https://gamebanana.com/mods/download/542409#FileInfo_1472284) (See [my notes](./notes/JHF.md) for instructions.)
- [Undertale Connect v1.3.4](https://landimizer.itch.io/ut-connect)
- [Undertale, but you play as Sans](https://gamebanana.com/mods/514736)
- [Undertale with a Gaster Blaster](https://gamebanana.com/mods/428457)
- [Undertale Random Souls](https://gamebanana.com/mods/514890)
- [Undertale Mouse Mod](https://gamebanana.com/mods/514892)
- [UNDERTALE: Wind Challenge](https://gamebanana.com/mods/565434)
- [UNDERTALE - MAGMATOMB](https://gamebanana.com/mods/708798)

### Deltarune
- [Deltarune Local Multiplayer Mod (Ver 19)](https://gamebanana.com/mods/601376) (by Yomsman)

## Mods that sadly do not work with UMMC on macOS
- [Undertale Together](https://www.moddb.com/mods/undertale-together) (the other versions of this mod also dont work.) (unknown why its broken)
- [Undertale Red & Yellow](https://gamejolt.com/games/undertale-red-yellow/877387) (.exe file is not compatible with macOS)
- [UNDERTALE Hard Mode: Director's Cut](https://gamejolt.com/games/uthardmodedc/973954) (.exe file is not compatible with macOS)
- [Undertale but a Gaster Blaster spawns every second](https://gamebanana.com/mods/538168) (load in idk why it crashes, but it does)
- [UNDERTALE: Monster Arena](https://gamebanana.com/mods/691720) (.exe file is not compatible with macOS)
