package help

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Default paths
const (
	DefaultSteamUndertaleApp   = "~/Library/Application Support/Steam/steamapps/common/Undertale/UNDERTALE.app"
	DefaultSteamUndertaleDir   = "~/Library/Application Support/Steam/steamapps/common/Undertale"
	DefaultSteamDeltaruneApp   = "~/Library/Application Support/Steam/steamapps/common/DELTARUNE/DELTARUNE.app"
	DefaultSteamDeltaruneDir   = "~/Library/Application Support/Steam/steamapps/common/DELTARUNE"
	DefaultWindowsDataPath     = "~/UMMC/windows/data.win"
	DefaultWindowsDataAlt      = "~/UMMC/windows/Undertale/data.win"
	DefaultDeltaruneWindowsDir = "~/UMMC/windows/deltarune"
	DefaultModsDir             = "~/UMMC/mods"
	DefaultBackupsDir          = "~/UMMC/Backup"
	DefaultButterscotchDir     = "~/UMMC/runtimes/butterscotch"
	ButterscotchArm64URL       = "https://nightly.link/ButterscotchRunner/Butterscotch/workflows/build/main/butterscotch-appkit-macos-arm64.zip"
	ButterscotchX86_64URL      = "https://nightly.link/ButterscotchRunner/Butterscotch/workflows/build/main/butterscotch-appkit-macos-x86_64.zip"
	UndertaleAppID             = "391540"
	DeltaruneAppID             = "1671210"
	GameUndertale              = "undertale"
	GameDeltarune              = "deltarune"
)

func NormalizeGame(game string) string {
	switch strings.ToLower(strings.TrimSpace(game)) {
	case "deltarune", "dr":
		return GameDeltarune
	default:
		return GameUndertale
	}
}

func GameDisplayName(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return "Deltarune"
	}
	return "Undertale"
}

func GameAppName(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return "DELTARUNE.app"
	}
	return "UNDERTALE.app"
}

func GameAppPath(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return FindDeltaruneApp("")
	}
	return FindUndertaleApp("")
}

func GameDirPath(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return DefaultSteamDeltaruneDir
	}
	return DefaultSteamUndertaleDir
}

func GameSaveDir(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return ExpandPath("~/Library/Application Support/com.tobyfox.deltarune")
	}
	return ExpandPath("~/Library/Application Support/com.tobyfox.undertale")
}

// GameSteamBuildID reads the installed Steam build ID from appmanifest_<appID>.acf.
func GameSteamBuildID(game string) string {
	appID := UndertaleAppID
	if NormalizeGame(game) == GameDeltarune {
		appID = DeltaruneAppID
	}
	manifestPath := ExpandPath(fmt.Sprintf("~/Library/Application Support/Steam/steamapps/appmanifest_%s.acf", appID))
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return ""
	}
	return parseSteamBuildID(data)
}

func parseSteamBuildID(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.EqualFold(strings.Trim(fields[0], `"`), "buildid") {
			return strings.Trim(fields[1], `"`)
		}
	}
	return ""
}

// FindCleanBackup returns the newest non-Windows backup matching the current build ID,
// falling back to the newest clean backup (e.g. legacy "1.08" or "vanilla").
func FindCleanBackup(game string) *BackupRecord {
	game = NormalizeGame(game)
	if rec, err := GetBackupByVersionOrIdForGame(game, GameDefaultVersion(game), ""); err == nil && rec != nil && !strings.HasSuffix(rec.Version, "-w") && !IsWinPatched(rec.BackupPath) {
		return rec
	}
	backups, err := GetBackupsForGame(game)
	if err != nil {
		return nil
	}
	for i := range backups {
		b := &backups[i]
		if !strings.HasSuffix(b.Version, "-w") && !IsWinPatched(b.BackupPath) {
			return b
		}
	}
	return nil
}

// RestoreCleanBackup restores the newest clean macOS backup for the given game.
func RestoreCleanBackup(game string, log LogFunc) error {
	rec := FindCleanBackup(game)
	if rec == nil {
		return fmt.Errorf("no clean macOS backup found for %s", GameDisplayName(game))
	}
	return RestoreBackupForGame(game, strconv.Itoa(rec.ID), "", true, log)
}

func GameDefaultVersion(game string) string {
	if buildID := GameSteamBuildID(game); buildID != "" {
		return buildID
	}
	if NormalizeGame(game) == GameDeltarune {
		return "vanilla"
	}
	return "1.08"
}

func GameWinDataPath(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return ExpandPath(filepath.Join(DefaultDeltaruneWindowsDir, "data.win"))
	}
	return FindWindowsDataPath("")
}

func GameWinDataExists(game string) (string, bool) {
	p := GameWinDataPath(game)
	if _, err := os.Stat(p); err == nil {
		return p, true
	}
	return p, false
}

func ModsBaseDir(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return ExpandPath("~/UMMC/mods/deltarune")
	}
	return ExpandPath(DefaultModsDir)
}

func GetModDir(rec *ModRecord) string {
	return filepath.Join(ModsBaseDir(rec.Game), rec.Name)
}

func backupDirForGame(game, version string) string {
	if NormalizeGame(game) == GameDeltarune {
		return ExpandPath(fmt.Sprintf("~/UMMC/Backup/deltarune_%s", version))
	}
	return ExpandPath(fmt.Sprintf("~/UMMC/Backup/undertale%s", version))
}

// GetDeltaruneChapters returns installed patchable targets in DELTARUNE.app ("launcher", "chapter1", ...).
func GetDeltaruneChapters(customAppPath string) []string {
	appPath := FindDeltaruneApp(customAppPath)
	resDir := filepath.Join(appPath, "Contents/Resources")
	var out []string
	if _, err := os.Stat(filepath.Join(resDir, "game.ios")); err == nil {
		out = append(out, "launcher")
	}
	entries, err := os.ReadDir(resDir)
	if err == nil {
		var chapters []string
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasPrefix(name, "chapter") && strings.HasSuffix(name, "_mac") {
				num := strings.TrimSuffix(strings.TrimPrefix(name, "chapter"), "_mac")
				if _, err := os.Stat(filepath.Join(resDir, name, "game.ios")); err == nil {
					chapters = append(chapters, "chapter"+num)
				}
			}
		}
		sort.Strings(chapters)
		out = append(out, chapters...)
	}
	if len(out) == 0 {
		return []string{"launcher"}
	}
	return out
}

func deltaruneTargetGameIos(appPath, target string) string {
	resDir := filepath.Join(appPath, "Contents/Resources")
	if target == "" || target == "launcher" {
		return filepath.Join(resDir, "game.ios")
	}
	num := strings.TrimPrefix(target, "chapter")
	return filepath.Join(resDir, fmt.Sprintf("chapter%s_mac", num), "game.ios")
}

var PatchesBaseURL = "https://storage.siemvk.nl/patches"

type SystemStatus struct {
	UndertaleAppPath      string
	UndertaleInstalled    bool
	UndertaleWinPatched   bool
	DeltaruneAppPath      string
	DeltaruneInstalled    bool
	DeltaruneWinPatched   bool
	WindowsDataPath       string
	WindowsDataExists     bool
	XdeltaPath            string
	XdeltaAvailable       bool
	SteamcmdPath          string
	SteamcmdAvailable     bool
	ButterscotchPath      string
	ButterscotchAvailable bool
	TotalBackups          int
	TotalMods             int
}

// LogFunc is a logging callback for operations.
type LogFunc func(msg string)

func defaultLog(msg string) {
	fmt.Println(msg)
}

// CheckSystemStatus inspects the system and returns current status.
func CheckSystemStatus() SystemStatus {
	var status SystemStatus

	// Check Undertale App
	appPath := FindUndertaleApp("")
	status.UndertaleAppPath = appPath
	if appPath != "" {
		if _, err := os.Stat(appPath); err == nil {
			status.UndertaleInstalled = true
			status.UndertaleWinPatched = IsWinPatched(appPath)
		}
	}

	// Check Deltarune App
	drAppPath := FindDeltaruneApp("")
	status.DeltaruneAppPath = drAppPath
	if drAppPath != "" {
		if _, err := os.Stat(drAppPath); err == nil {
			status.DeltaruneInstalled = true
			status.DeltaruneWinPatched = IsWinPatched(drAppPath)
		}
	}

	// Check Windows Data
	winData := FindWindowsDataPath("")
	status.WindowsDataPath = winData
	if winData != "" {
		if _, err := os.Stat(winData); err == nil {
			status.WindowsDataExists = true
		}
	}

	// Check xdelta3
	if bin, err := exec.LookPath("xdelta3"); err == nil {
		status.XdeltaPath = bin
		status.XdeltaAvailable = true
	} else if _, err := os.Stat("/opt/homebrew/bin/xdelta3"); err == nil {
		status.XdeltaPath = "/opt/homebrew/bin/xdelta3"
		status.XdeltaAvailable = true
	} else if _, err := os.Stat("/usr/local/bin/xdelta3"); err == nil {
		status.XdeltaPath = "/usr/local/bin/xdelta3"
		status.XdeltaAvailable = true
	}

	// Check steamcmd
	if bin, err := exec.LookPath("steamcmd"); err == nil {
		status.SteamcmdPath = bin
		status.SteamcmdAvailable = true
	} else if _, err := os.Stat("/opt/homebrew/bin/steamcmd"); err == nil {
		status.SteamcmdPath = "/opt/homebrew/bin/steamcmd"
		status.SteamcmdAvailable = true
	} else if _, err := os.Stat("/usr/local/bin/steamcmd"); err == nil {
		status.SteamcmdPath = "/usr/local/bin/steamcmd"
		status.SteamcmdAvailable = true
	}

	// Check Butterscotch runtime
	bsDir := ExpandPath(DefaultButterscotchDir)
	status.ButterscotchPath = bsDir
	if fi, err := os.Stat(bsDir); err == nil && fi.IsDir() {
		entries, _ := os.ReadDir(bsDir)
		if len(entries) > 0 {
			status.ButterscotchAvailable = true
		}
	}

	// Count backups & mods
	if backups, err := GetBackups(); err == nil {
		status.TotalBackups = len(backups)
	}
	if mods, err := GetMods(); err == nil {
		status.TotalMods = len(mods)
	}

	return status
}

// FindUndertaleApp searches for the UNDERTALE.app bundle.
func FindUndertaleApp(customPath string) string {
	candidates := []string{
		customPath,
		DefaultSteamUndertaleApp,
		filepath.Join(DefaultSteamUndertaleDir, "UNDERTALE.app"),
		"/Applications/UNDERTALE.app",
		"~/Applications/UNDERTALE.app",
	}

	for _, c := range candidates {
		if c == "" {
			continue
		}
		exp := ExpandPath(c)
		if strings.HasSuffix(exp, ".app") {
			if _, err := os.Stat(exp); err == nil {
				return exp
			}
		} else {
			appInDir := filepath.Join(exp, "UNDERTALE.app")
			if _, err := os.Stat(appInDir); err == nil {
				return appInDir
			}
		}
	}

	// Return standard default if not found
	return ExpandPath(DefaultSteamUndertaleApp)
}

// FindDeltaruneApp searches for the DELTARUNE.app bundle.
func FindDeltaruneApp(customPath string) string {
	candidates := []string{
		customPath,
		DefaultSteamDeltaruneApp,
		"~/Library/Application Support/Steam/steamapps/common/Deltarune/DELTARUNE.app",
		"/Applications/DELTARUNE.app",
		"~/Applications/DELTARUNE.app",
	}

	for _, c := range candidates {
		if c == "" {
			continue
		}
		exp := ExpandPath(c)
		if strings.HasSuffix(exp, ".app") {
			if _, err := os.Stat(exp); err == nil {
				return exp
			}
		} else {
			appInDir := filepath.Join(exp, "DELTARUNE.app")
			if _, err := os.Stat(appInDir); err == nil {
				return appInDir
			}
		}
	}

	return ExpandPath(DefaultSteamDeltaruneApp)
}

// FindWindowsDataPath locates data.win from downloaded Windows Undertale.
func FindWindowsDataPath(customPath string) string {
	candidates := []string{
		customPath,
		DefaultWindowsDataPath,
		DefaultWindowsDataAlt,
	}

	for _, c := range candidates {
		if c == "" {
			continue
		}
		exp := ExpandPath(c)
		if _, err := os.Stat(exp); err == nil {
			return exp
		}
	}
	return ExpandPath(DefaultWindowsDataPath)
}

// IsWinPatched reports whether the given .app bundle has the winpatchdetect marker file.
func IsWinPatched(appPath string) bool {
	if appPath == "" {
		return false
	}
	for _, detectPath := range []string{
		filepath.Join(appPath, "Contents/Resources/winpatchdetect"),
		filepath.Join(appPath, "winpatchdetect"),
		filepath.Join(filepath.Dir(appPath), "winpatchdetect"),
	} {
		if _, err := os.Stat(detectPath); err == nil {
			return true
		}
	}
	return false
}

// CreateBackupAction creates a backup of Undertale.
func CreateBackupAction(gameDir, version string, force bool, log LogFunc) error {
	return CreateBackupForGame(GameUndertale, gameDir, version, force, log)
}

// CreateBackupForGame creates a backup of the specified game.
func CreateBackupForGame(game, gameDir, version string, force bool, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)
	appName := GameAppName(game)
	displayName := GameDisplayName(game)

	if gameDir == "" {
		gameDir = GameAppPath(game)
	} else {
		gameDir = ExpandPath(gameDir)
	}

	var appPath string
	if strings.HasSuffix(gameDir, ".app") || filepath.Base(gameDir) == appName {
		appPath = gameDir
	} else if _, err := os.Stat(filepath.Join(gameDir, appName)); err == nil {
		appPath = filepath.Join(gameDir, appName)
	} else {
		appPath = gameDir
	}

	if _, err := os.Stat(appPath); err != nil {
		return fmt.Errorf("%s not found at %s: %w", displayName, appPath, err)
	}

	log(fmt.Sprintf("Found %s at: %s", displayName, appPath))

	if version == "" {
		version = GameDefaultVersion(game)
	}

	if IsWinPatched(appPath) {
		if !strings.HasSuffix(version, "-w") {
			version = version + "-w"
		}
		log("Detected Windows data injection (winpatchdetect). Using version: " + version)
	}

	backupDir := backupDirForGame(game, version)
	dstPath := filepath.Join(backupDir, filepath.Base(appPath))

	log(fmt.Sprintf("Copying game files to backup folder %s...", dstPath))
	if err := CopyFile(appPath, dstPath, force); err != nil {
		return fmt.Errorf("error backing up %s: %w", displayName, err)
	}

	if db, err := GetDB(); err == nil {
		defer db.Close()
		_, _ = db.Exec("INSERT INTO backups (game, version, app_path, backup_path) VALUES (?, ?, ?, ?)", game, version, appPath, dstPath)
	}

	log(fmt.Sprintf("Successfully backed up %s version %s to %s", displayName, version, dstPath))
	return nil
}

// RestoreBackupAction restores an Undertale backup.
func RestoreBackupAction(versionOrId string, customTarget string, force bool, log LogFunc) error {
	return RestoreBackupForGame(GameUndertale, versionOrId, customTarget, force, log)
}

// RestoreBackupForGame restores a backup for the specified game.
func RestoreBackupForGame(game, versionOrId string, customTarget string, force bool, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)
	appName := GameAppName(game)
	displayName := GameDisplayName(game)

	if versionOrId == "" {
		return errors.New("no backup version or ID specified")
	}

	var version string
	var id string
	if _, err := strconv.Atoi(versionOrId); err == nil {
		id = versionOrId
	} else {
		version = versionOrId
	}

	targetLocation := GameAppPath(game)
	if customTarget != "" {
		targetLocation = customTarget
	}

	var srcAppPath string
	rec, dbErr := GetBackupByVersionOrIdForGame(game, version, id)
	if dbErr == nil && rec != nil && rec.BackupPath != "" {
		srcAppPath = rec.BackupPath
		if rec.AppPath != "" && customTarget == "" {
			targetLocation = rec.AppPath
		}
		version = rec.Version
		game = NormalizeGame(rec.Game)
		appName = GameAppName(game)
		displayName = GameDisplayName(game)
	} else {
		backupSrcDir := backupDirForGame(game, version)
		if strings.HasSuffix(backupSrcDir, ".app") || filepath.Base(backupSrcDir) == appName {
			srcAppPath = backupSrcDir
		} else if _, err := os.Stat(filepath.Join(backupSrcDir, appName)); err == nil {
			srcAppPath = filepath.Join(backupSrcDir, appName)
		} else {
			srcAppPath = backupSrcDir
		}
	}

	if _, err := os.Stat(srcAppPath); err != nil {
		return fmt.Errorf("backup for %s %s not found at %s: %w", displayName, versionOrId, srcAppPath, err)
	}

	targetDir := ExpandPath(targetLocation)
	var dstAppPath string
	if strings.HasSuffix(targetDir, ".app") || filepath.Base(targetDir) == appName {
		dstAppPath = targetDir
	} else {
		dstAppPath = filepath.Join(targetDir, appName)
	}

	log(fmt.Sprintf("Restoring %s backup '%s' from %s to %s...", displayName, version, srcAppPath, dstAppPath))
	if err := CopyFile(srcAppPath, dstAppPath, force); err != nil {
		return fmt.Errorf("error restoring %s: %w", displayName, err)
	}

	_ = os.Remove(filepath.Join(dstAppPath, "Contents/Resources/butterscotch"))
	_ = os.Remove(filepath.Join(dstAppPath, "Contents/MacOS/butterscotch"))

	log(fmt.Sprintf("Successfully restored %s version %s!", displayName, version))
	return nil
}

// RemoveBackupAction deletes a backup from disk and DB.
func RemoveBackupAction(versionOrId string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}

	var version string
	var id string
	if _, err := strconv.Atoi(versionOrId); err == nil {
		id = versionOrId
	} else {
		version = versionOrId
	}

	rec, err := GetBackupByVersionOrId(version, id)
	if err != nil || rec == nil {
		return fmt.Errorf("backup not found: %w", err)
	}

	if rec.BackupPath != "" {
		deletePath := ExpandPath(rec.BackupPath)
		if strings.HasSuffix(deletePath, ".app") {
			deletePath = filepath.Dir(deletePath)
		}
		if err := os.RemoveAll(deletePath); err != nil {
			log(fmt.Sprintf("Warning: Failed to delete folder %s: %v", deletePath, err))
		} else {
			log(fmt.Sprintf("Deleted backup folder: %s", deletePath))
		}
	}

	if err := DeleteBackup(rec.ID); err != nil {
		return fmt.Errorf("error deleting backup record from DB: %w", err)
	}

	log(fmt.Sprintf("Successfully removed backup '%s' (ID: %d)", rec.Version, rec.ID))
	return nil
}

// ModConfigFile represents optional metadata in a mod directory.
type ModConfigFile struct {
	ConfigVersion string `json:"config_version"`
	Metadata      struct {
		ID               string   `json:"id"`
		Name             string   `json:"name"`
		Version          string   `json:"version"`
		Author           string   `json:"author"`
		Description      string   `json:"description"`
		Game             string   `json:"game"`
		GameVersion      string   `json:"game_version"`
		Tags             []string `json:"tags"`
		UseVanillaSaves  bool     `json:"use_vanilla_saves,omitempty"`
		InstallToAppRoot bool     `json:"install_to_app_root,omitempty"`
		UseButterscotch  bool     `json:"use_butterscotch,omitempty"`
	} `json:"metadata"`
	Files map[string]interface{} `json:"files"`
}

// ReadModConfig attempts to parse mod_config.json in a directory.
func ReadModConfig(dirPath string) (*ModConfigFile, error) {
	cfgPath := filepath.Join(ExpandPath(dirPath), "mod_config.json")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, err
	}
	var cfg ModConfigFile
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// IsButterscotchInstalled returns true if the Butterscotch runtime is downloaded and present.
func IsButterscotchInstalled() bool {
	dir := ExpandPath(DefaultButterscotchDir)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return false
	}
	return true
}

// FindButterscotchRunner locates the executable binary inside the Butterscotch runtime folder.
func FindButterscotchRunner() (string, error) {
	dir := ExpandPath(DefaultButterscotchDir)
	if !IsButterscotchInstalled() {
		return "", errors.New("butterscotch runtime is not installed")
	}

	candidates := []string{
		filepath.Join(dir, "butterscotch"),
		filepath.Join(dir, "Butterscotch"),
		filepath.Join(dir, "Mac_Runner"),
		filepath.Join(dir, "Butterscotch.app/Contents/MacOS/butterscotch"),
		filepath.Join(dir, "Butterscotch.app/Contents/MacOS/Butterscotch"),
		filepath.Join(dir, "Butterscotch.app/Contents/MacOS/Mac_Runner"),
	}

	for _, cand := range candidates {
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand, nil
		}
	}

	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() && !strings.HasSuffix(e.Name(), ".json") && !strings.HasSuffix(e.Name(), ".txt") && !strings.HasSuffix(e.Name(), ".zip") {
				return filepath.Join(dir, e.Name()), nil
			}
		}
	}

	return "", fmt.Errorf("no runner binary found in %s", dir)
}

// AddModAction copies an Undertale mod directory to ~/UMMC/mods/<name> and registers it.
func AddModAction(folderPath, name, maker, base string, isMacos, useVanillaSaves, installToAppRoot, useButterscotch, force bool, log LogFunc) (*ModRecord, error) {
	return AddModActionForGame(GameUndertale, folderPath, name, maker, base, isMacos, useVanillaSaves, installToAppRoot, useButterscotch, force, log)
}

// AddModActionForGame copies a mod directory and registers it for the specified game.
func AddModActionForGame(game, folderPath, name, maker, base string, isMacos, useVanillaSaves, installToAppRoot, useButterscotch, force bool, log LogFunc) (*ModRecord, error) {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	if useButterscotch && !IsButterscotchInstalled() {
		return nil, fmt.Errorf("butterscotch runtime is not installed. Please download it first using 'UMMC download-butterscotch' or in the GUI Tools tab")
	}

	folderPath = ExpandPath(folderPath)
	absPath, err := filepath.Abs(folderPath)
	if err == nil {
		folderPath = absPath
	}

	info, err := os.Stat(folderPath)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("mod folder not found or not a directory: %s", folderPath)
	}

	modCfg, _ := ReadModConfig(folderPath)
	if modCfg != nil {
		log("Loaded metadata from mod_config.json")
		if modCfg.Metadata.UseVanillaSaves {
			useVanillaSaves = true
		}
		if modCfg.Metadata.InstallToAppRoot {
			installToAppRoot = true
		}
		if modCfg.Metadata.UseButterscotch {
			if !IsButterscotchInstalled() {
				log("Notice: Mod config requests Butterscotch, but Butterscotch runtime is not installed.")
			} else {
				useButterscotch = true
			}
		}
	}

	if name == "" && modCfg != nil && modCfg.Metadata.Name != "" {
		name = modCfg.Metadata.Name
	}
	if name == "" {
		name = filepath.Base(folderPath)
	}

	if maker == "" && modCfg != nil && modCfg.Metadata.Author != "" {
		maker = modCfg.Metadata.Author
	}
	if maker == "" {
		maker = "Unknown"
	}

	if base == "" && modCfg != nil && modCfg.Metadata.GameVersion != "" {
		base = modCfg.Metadata.GameVersion
	}
	if base == "" {
		base = GameDefaultVersion(game)
	}

	if !isMacos && !strings.HasSuffix(base, "-w") {
		base = base + "-w"
	} else if isMacos && strings.HasSuffix(base, "-w") {
		base = strings.TrimSuffix(base, "-w")
	}

	dstPath := filepath.Join(ModsBaseDir(game), name)
	log(fmt.Sprintf("Installing %s mod '%s' to %s...", GameDisplayName(game), name, dstPath))

	if err := CopyDir(folderPath, dstPath, force); err != nil {
		return nil, fmt.Errorf("error copying mod directory: %w", err)
	}

	// Update mod_config.json in destination
	cfgDstPath := filepath.Join(dstPath, "mod_config.json")
	var cfgToSave ModConfigFile
	if cfgData, err := os.ReadFile(cfgDstPath); err == nil {
		_ = json.Unmarshal(cfgData, &cfgToSave)
	}
	cfgToSave.Metadata.Name = name
	cfgToSave.Metadata.Author = maker
	cfgToSave.Metadata.Game = game
	cfgToSave.Metadata.GameVersion = base
	cfgToSave.Metadata.UseVanillaSaves = useVanillaSaves
	cfgToSave.Metadata.InstallToAppRoot = installToAppRoot
	cfgToSave.Metadata.UseButterscotch = useButterscotch
	if updatedJson, err := json.MarshalIndent(cfgToSave, "", "  "); err == nil {
		_ = os.WriteFile(cfgDstPath, updatedJson, 0644)
	}

	id, err := AddModForGame(game, base, name, maker, useVanillaSaves, installToAppRoot, useButterscotch)
	if err != nil {
		log(fmt.Sprintf("Warning: failed to write to database: %v", err))
	}

	log(fmt.Sprintf("Successfully installed %s mod '%s' (Maker: %s, Base: %s, Vanilla Saves: %v, Root Mode: %v, Butterscotch: %v)!", GameDisplayName(game), name, maker, base, useVanillaSaves, installToAppRoot, useButterscotch))
	return &ModRecord{ID: int(id), Base: base, Name: name, Maker: maker, Game: game, UseVanillaSaves: useVanillaSaves, InstallToAppRoot: installToAppRoot, UseButterscotch: useButterscotch}, nil
}

// resolvePatchTarget picks the target game.ios path for a mod .xdelta file.
// For Deltarune, files starting with chapter<N> target chapter<N>_mac/game.ios.
func resolvePatchTarget(game, targetAppPath, patchName string) string {
	defaultPath := filepath.Join(targetAppPath, "Contents/Resources/game.ios")
	if NormalizeGame(game) != GameDeltarune {
		return defaultPath
	}
	lower := strings.ToLower(patchName)
	if strings.HasPrefix(lower, "chapter") {
		rest := strings.TrimPrefix(lower, "chapter")
		digits := ""
		for _, r := range rest {
			if r >= '0' && r <= '9' {
				digits += string(r)
			} else {
				break
			}
		}
		if digits != "" {
			return filepath.Join(targetAppPath, "Contents/Resources", fmt.Sprintf("chapter%s_mac", digits), "game.ios")
		}
	}
	return defaultPath
}

// ApplyModAction applies the specified mod to its target game (Undertale or Deltarune).
func ApplyModAction(nameOrId string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}

	var name string
	var id string
	if _, err := strconv.Atoi(nameOrId); err == nil {
		id = nameOrId
	} else {
		name = nameOrId
	}

	rec, err := GetModByNameOrId(name, id)
	if err != nil || rec == nil {
		return fmt.Errorf("mod not found: %w", err)
	}
	game := NormalizeGame(rec.Game)
	displayName := GameDisplayName(game)

	modDirPath := GetModDir(rec)
	if _, err := os.Stat(modDirPath); os.IsNotExist(err) {
		return fmt.Errorf("mod directory not found on disk at %s", modDirPath)
	}

	targetAppPath := GameAppPath(game)
	if _, err := os.Stat(targetAppPath); err != nil {
		return fmt.Errorf("%s app not found at %s", displayName, targetAppPath)
	}
	targetGameIosPath := filepath.Join(targetAppPath, "Contents/Resources/game.ios")

	// 1. Restore base game backup if available
	backupRec, errBackup := GetBackupByVersionOrIdForGame(game, rec.Base, "")
	if errBackup == nil && backupRec != nil && backupRec.BackupPath != "" {
		log(fmt.Sprintf("Restoring %s base backup version %s...", displayName, rec.Base))
		if err := CopyFile(backupRec.BackupPath, targetAppPath, true); err != nil {
			log(fmt.Sprintf("Warning: Failed to restore base backup: %v", err))
		}
	} else {
		cleanBase := strings.TrimSuffix(rec.Base, "-w")
		if backupRec2, errBackup2 := GetBackupByVersionOrIdForGame(game, cleanBase, ""); errBackup2 == nil && backupRec2 != nil && backupRec2.BackupPath != "" {
			log(fmt.Sprintf("Restoring %s base backup version %s...", displayName, cleanBase))
			if err := CopyFile(backupRec2.BackupPath, targetAppPath, true); err != nil {
				log(fmt.Sprintf("Warning: Failed to restore base backup: %v", err))
			}
			if strings.HasSuffix(rec.Base, "-w") {
				if _, hasWin := GameWinDataExists(game); !hasWin {
					log("Windows data.win missing — downloading conversion patch automatically...")
					var dlErr error
					if game == GameDeltarune {
						_, dlErr = DownloadDeltarunePatchesAction("", "", log)
					} else {
						_, dlErr = DownloadWindowsPatchAction("", "", log)
					}
					if dlErr != nil {
						return fmt.Errorf("failed to prepare Windows data.win: %w", dlErr)
					}
				}
				if err := InjectWindowsDataForGame(game, "", targetAppPath, log); err != nil {
					return fmt.Errorf("failed to inject Windows data for -w base: %w", err)
				}
			}
		} else if strings.HasSuffix(rec.Base, "-w") && !IsWinPatched(targetAppPath) {
			log(fmt.Sprintf("Setting up %s Windows base automatically...", displayName))
			if err := EnsureWindowsBase(game, log); err != nil {
				return fmt.Errorf("failed to prepare %s Windows base: %w", displayName, err)
			}
		} else {
			log(fmt.Sprintf("Notice: No backup found for %s base '%s'. Applying mod directly onto current install.", displayName, rec.Base))
		}
	}

	entries, errDir := os.ReadDir(modDirPath)
	if errDir != nil {
		return fmt.Errorf("error reading mod directory: %w", errDir)
	}

	if rec.InstallToAppRoot {
		log(fmt.Sprintf("Applying mod in Root Mode (copying into %s root)...", GameAppName(game)))
		for _, entry := range entries {
			nameLower := strings.ToLower(entry.Name())
			if nameLower == "mod_config.json" {
				continue
			}
			src := filepath.Join(modDirPath, entry.Name())
			dst := filepath.Join(targetAppPath, entry.Name())

			if entry.IsDir() {
				errWalk := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
					if err != nil {
						return err
					}
					rel, _ := filepath.Rel(src, path)
					targetDest := filepath.Join(dst, rel)
					if d.IsDir() {
						return os.MkdirAll(targetDest, 0755)
					}
					if err := CopyFile(path, targetDest, true); err != nil {
						log(fmt.Sprintf("Warning: Failed to copy %s: %v", rel, err))
					}
					if strings.Contains(targetDest, "/MacOS/") || strings.HasSuffix(targetDest, "/Mac_Runner") {
						_ = os.Chmod(targetDest, 0755)
					}
					return nil
				})
				if errWalk != nil {
					log(fmt.Sprintf("Warning: Failed copying directory %s: %v", entry.Name(), errWalk))
				}
			} else {
				if strings.HasSuffix(nameLower, ".xdelta") {
					targetPatchPath := resolvePatchTarget(game, targetAppPath, entry.Name())
					log(fmt.Sprintf("Applying patch '%s' to %s...", entry.Name(), displayName))
					_ = PatchFileForce(targetPatchPath, src, true)
				} else {
					if err := CopyFile(src, dst, true); err != nil {
						log(fmt.Sprintf("Warning: Failed to copy %s: %v", entry.Name(), err))
					}
				}
			}
		}
	} else {
		// Normal mode: Assets go into Contents/Resources/
		resourcesDir := filepath.Join(targetAppPath, "Contents/Resources")

		// 2. Apply any .xdelta patch in the mod folder
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".xdelta") {
				patchFile := filepath.Join(modDirPath, entry.Name())
				patchTarget := resolvePatchTarget(game, targetAppPath, entry.Name())
				log(fmt.Sprintf("Applying patch '%s' to %s...", entry.Name(), patchTarget))
				if err := PatchFileForce(patchTarget, patchFile, true); err != nil {
					return fmt.Errorf("error applying mod patch: %w", err)
				}
			}
		}

		// 3. Copy all other files to Contents/Resources/
		for _, entry := range entries {
			nameLower := strings.ToLower(entry.Name())
			if strings.HasSuffix(nameLower, ".xdelta") || nameLower == "mod_config.json" {
				continue
			}

			src := filepath.Join(modDirPath, entry.Name())
			var dst string
			if nameLower == "data.win" {
				dst = targetGameIosPath
			} else if game == GameDeltarune && entry.IsDir() && strings.HasPrefix(nameLower, "chapter") && strings.HasSuffix(nameLower, "_windows") {
				num := strings.TrimSuffix(strings.TrimPrefix(nameLower, "chapter"), "_windows")
				chapterMacDir := filepath.Join(resourcesDir, fmt.Sprintf("chapter%s_mac", num))
				_ = os.MkdirAll(chapterMacDir, 0755)
				if err := CopyDirContentsMapWinData(src, chapterMacDir); err != nil {
					log(fmt.Sprintf("Warning: Failed to copy %s: %v", entry.Name(), err))
				}
				continue
			} else {
				dst = filepath.Join(resourcesDir, entry.Name())
			}

			if err := CopyFile(src, dst, true); err != nil {
				log(fmt.Sprintf("Warning: Failed to copy %s: %v", entry.Name(), err))
			}
		}
	}

	// 4. Inject Butterscotch runner if enabled for this mod
	resourcesDir := filepath.Join(targetAppPath, "Contents/Resources")
	macosDir := filepath.Join(targetAppPath, "Contents/MacOS")

	if rec.UseButterscotch {
		if !IsButterscotchInstalled() {
			return fmt.Errorf("mod '%s' is configured to use the Butterscotch runner, but Butterscotch is not installed. Download it first using 'UMMC download-butterscotch' or via the GUI Tools tab", rec.Name)
		}
		runnerPath, errRunner := FindButterscotchRunner()
		if errRunner != nil {
			return fmt.Errorf("failed to locate Butterscotch runner binary: %w", errRunner)
		}

		_ = os.MkdirAll(resourcesDir, 0755)
		_ = os.MkdirAll(macosDir, 0755)

		// 1. Put Butterscotch runner in the folder with data/game.ios
		bsInResources := filepath.Join(resourcesDir, "butterscotch")
		log(fmt.Sprintf("Placing Butterscotch runner in %s with game data...", resourcesDir))
		if err := CopyFile(runnerPath, bsInResources, true); err != nil {
			log(fmt.Sprintf("Warning: Failed to copy Butterscotch runner to %s: %v", bsInResources, err))
		}
		_ = os.Chmod(bsInResources, 0755)

		// Also copy as Mac_Runner in Resources
		_ = CopyFile(runnerPath, filepath.Join(resourcesDir, "Mac_Runner"), true)
		_ = os.Chmod(filepath.Join(resourcesDir, "Mac_Runner"), 0755)

		// 2. Put Butterscotch runner in Contents/MacOS/
		dstRunner := filepath.Join(macosDir, "Mac_Runner")
		log(fmt.Sprintf("Injecting Butterscotch runner into %s...", dstRunner))
		if err := CopyFile(runnerPath, dstRunner, true); err != nil {
			log(fmt.Sprintf("Warning: Failed to copy Butterscotch runner to Mac_Runner: %v", err))
		}
		_ = os.Chmod(dstRunner, 0755)

		_ = CopyFile(runnerPath, filepath.Join(macosDir, "butterscotch"), true)
		_ = os.Chmod(filepath.Join(macosDir, "butterscotch"), 0755)

		// Ensure data.ios / data.win aliases exist alongside game.ios if needed
		gameIosPath := filepath.Join(resourcesDir, "game.ios")
		dataIosPath := filepath.Join(resourcesDir, "data.ios")
		dataWinPath := filepath.Join(resourcesDir, "data.win")
		if _, err := os.Stat(gameIosPath); err == nil {
			if _, errData := os.Stat(dataIosPath); os.IsNotExist(errData) {
				_ = CopyFile(gameIosPath, dataIosPath, true)
			}
			if _, errWin := os.Stat(dataWinPath); os.IsNotExist(errWin) {
				_ = CopyFile(gameIosPath, dataWinPath, true)
			}
		}
	} else {
		// Clean up any previously copied butterscotch runner binaries if mod is not using Butterscotch
		_ = os.Remove(filepath.Join(resourcesDir, "butterscotch"))
		_ = os.Remove(filepath.Join(macosDir, "butterscotch"))
	}

	log(fmt.Sprintf("Successfully applied mod '%s'!", rec.Name))
	return nil
}

// CopyDirContentsMapWinData copies directory contents, renaming data.win to game.ios.
func CopyDirContentsMapWinData(srcDir, dstDir string) error {
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(srcDir, path)
		if rel == "." {
			return nil
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if strings.EqualFold(filepath.Base(path), "data.win") {
			target = filepath.Join(filepath.Dir(target), "game.ios")
		}
		return CopyFile(path, target, true)
	})
}

// RemoveModAction deletes a mod from disk and DB.
func RemoveModAction(nameOrId string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}

	var name string
	var id string
	if _, err := strconv.Atoi(nameOrId); err == nil {
		id = nameOrId
	} else {
		name = nameOrId
	}

	rec, err := GetModByNameOrId(name, id)
	if err != nil || rec == nil {
		return fmt.Errorf("mod not found: %w", err)
	}

	modDirPath := GetModDir(rec)
	if err := os.RemoveAll(modDirPath); err != nil {
		log(fmt.Sprintf("Warning: Failed to delete mod folder %s: %v", modDirPath, err))
	} else {
		log(fmt.Sprintf("Deleted mod folder from disk: %s", modDirPath))
	}

	if err := DeleteMod(rec.ID); err != nil {
		return fmt.Errorf("error deleting mod from DB: %w", err)
	}

	log(fmt.Sprintf("Successfully removed mod '%s' (ID: %d)!", rec.Name, rec.ID))
	return nil
}

// UpdateModMetadataAction updates a mod's name, maker, base, and options in the database, renames folders, and updates config files.
func UpdateModMetadataAction(id int, newName, newMaker, newBase string, isMacos, useVanillaSaves, installToAppRoot, useButterscotch bool, log LogFunc) (*ModRecord, error) {
	if log == nil {
		log = defaultLog
	}

	if useButterscotch && !IsButterscotchInstalled() {
		return nil, fmt.Errorf("butterscotch runtime is not installed. Please download it first using 'UMMC download-butterscotch' or in the GUI Tools tab")
	}

	newName = strings.TrimSpace(newName)
	if newName == "" {
		return nil, fmt.Errorf("mod name cannot be empty")
	}
	if newMaker == "" {
		newMaker = "Unknown"
	}

	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var oldName, oldMaker, oldBase, oldGame string
	err = db.QueryRow("SELECT name, maker, base, COALESCE(game, 'undertale') FROM mods WHERE id = ?", id).Scan(&oldName, &oldMaker, &oldBase, &oldGame)
	if err != nil {
		return nil, fmt.Errorf("mod with ID %d not found in database: %w", id, err)
	}
	oldGame = NormalizeGame(oldGame)

	if newBase == "" {
		newBase = GameDefaultVersion(oldGame)
	}

	if isMacos && strings.HasSuffix(newBase, "-w") {
		newBase = strings.TrimSuffix(newBase, "-w")
	} else if !isMacos && !strings.HasSuffix(newBase, "-w") {
		newBase = newBase + "-w"
	}

	// If name changed, rename mod directory and saves directory
	if oldName != newName {
		oldModDir := filepath.Join(ModsBaseDir(oldGame), oldName)
		newModDir := filepath.Join(ModsBaseDir(oldGame), newName)

		if _, err := os.Stat(oldModDir); err == nil {
			if _, err := os.Stat(newModDir); err == nil && oldModDir != newModDir {
				return nil, fmt.Errorf("a mod folder named '%s' already exists", newName)
			}
			log(fmt.Sprintf("Renaming mod folder from '%s' to '%s'...", oldName, newName))
			if err := os.Rename(oldModDir, newModDir); err != nil {
				return nil, fmt.Errorf("failed to rename mod folder: %w", err)
			}
		}

		// Rename saves folder if present
		oldSavesDir := filepath.Join(SaveBaseDir(oldGame), oldName)
		newSavesDir := filepath.Join(SaveBaseDir(oldGame), newName)
		if _, err := os.Stat(oldSavesDir); err == nil {
			log(fmt.Sprintf("Moving associated saves from '%s' to '%s'...", oldName, newName))
			_ = os.Rename(oldSavesDir, newSavesDir)
		}

		// Update saves table
		_, _ = db.Exec("UPDATE saves SET mod_name = ? WHERE game = ? AND mod_name = ?", newName, oldGame, oldName)

		// Update active save info if currently active
		if activeInfo, _ := GetActiveSaveInfoForGame(oldGame); activeInfo != nil && activeInfo.ModName == oldName {
			_ = WriteSaveInfoForGame(oldGame, GameSaveDir(oldGame), activeInfo.Name, newName)
		}
	}

	vanillaSavesInt := 0
	if useVanillaSaves {
		vanillaSavesInt = 1
	}
	rootModeInt := 0
	if installToAppRoot {
		rootModeInt = 1
	}
	butterscotchInt := 0
	if useButterscotch {
		butterscotchInt = 1
	}

	// Update DB record
	_, err = db.Exec("UPDATE mods SET name = ?, maker = ?, base = ?, use_vanilla_saves = ?, install_to_app_root = ?, use_butterscotch = ? WHERE id = ?", newName, newMaker, newBase, vanillaSavesInt, rootModeInt, butterscotchInt, id)
	if err != nil {
		return nil, fmt.Errorf("failed to update mod in database: %w", err)
	}

	// Update mod_config.json if present
	modDir := filepath.Join(ModsBaseDir(oldGame), newName)
	cfgPath := filepath.Join(modDir, "mod_config.json")
	if cfgData, err := os.ReadFile(cfgPath); err == nil {
		var cfg ModConfigFile
		if err := json.Unmarshal(cfgData, &cfg); err == nil {
			cfg.Metadata.Name = newName
			cfg.Metadata.Author = newMaker
			cfg.Metadata.Game = oldGame
			cfg.Metadata.GameVersion = newBase
			cfg.Metadata.UseVanillaSaves = useVanillaSaves
			cfg.Metadata.InstallToAppRoot = installToAppRoot
			cfg.Metadata.UseButterscotch = useButterscotch
			if updatedJson, err := json.MarshalIndent(cfg, "", "  "); err == nil {
				_ = os.WriteFile(cfgPath, updatedJson, 0644)
			}
		}
	}

	log(fmt.Sprintf("Successfully updated mod metadata for '%s' (Maker: %s, Base: %s, Vanilla Saves: %v, Root Mode: %v, Butterscotch: %v)!", newName, newMaker, newBase, useVanillaSaves, installToAppRoot, useButterscotch))
	return &ModRecord{
		ID:               id,
		Name:             newName,
		Maker:            newMaker,
		Base:             newBase,
		Game:             oldGame,
		UseVanillaSaves:  useVanillaSaves,
		InstallToAppRoot: installToAppRoot,
		UseButterscotch:  useButterscotch,
	}, nil
}

// QuickPatchAction applies an xdelta patch file to Undertale.
func QuickPatchAction(patchFile string, useWinData, force bool, log LogFunc) error {
	return QuickPatchForGame(GameUndertale, "", patchFile, useWinData, force, log)
}

// QuickPatchForGame applies an xdelta patch file to the given game (and chapter target for Deltarune).
func QuickPatchForGame(game, chapter, patchFile string, useWinData, force bool, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	patchFile = ExpandPath(patchFile)
	if _, err := os.Stat(patchFile); err != nil {
		return fmt.Errorf("patch file not found: %s", patchFile)
	}

	targetApp := GameAppPath(game)
	var targetPath string
	var winDataPath string
	if game == GameDeltarune {
		targetPath = deltaruneTargetGameIos(targetApp, chapter)
		if chapter == "" || chapter == "launcher" {
			winDataPath = ExpandPath(filepath.Join(DefaultDeltaruneWindowsDir, "data.win"))
		} else {
			num := strings.TrimPrefix(chapter, "chapter")
			winDataPath = ExpandPath(filepath.Join(DefaultDeltaruneWindowsDir, fmt.Sprintf("chapter%s_windows", num), "data.win"))
		}
	} else {
		targetPath = filepath.Join(targetApp, "Contents/Resources/game.ios")
		winDataPath = FindWindowsDataPath("")
	}

	if useWinData {
		if _, err := os.Stat(winDataPath); err != nil {
			log("Windows data.win missing — downloading conversion patch automatically...")
			var dlErr error
			if game == GameDeltarune {
				_, dlErr = DownloadDeltarunePatchesAction("", "", log)
			} else {
				_, dlErr = DownloadWindowsPatchAction("", "", log)
			}
			if dlErr != nil {
				return fmt.Errorf("failed to download Windows data.win: %w", dlErr)
			}
		}
		log(fmt.Sprintf("Copying %s to %s...", winDataPath, targetPath))
		if err := CopyFile(winDataPath, targetPath, true); err != nil {
			return fmt.Errorf("error copying Windows data.win: %w", err)
		}
	}

	log(fmt.Sprintf("Applying patch %s to %s...", filepath.Base(patchFile), targetPath))
	if err := PatchFileForce(targetPath, patchFile, force); err != nil {
		return fmt.Errorf("error patching %s: %w", GameDisplayName(game), err)
	}

	log(fmt.Sprintf("Successfully patched %s!", GameDisplayName(game)))
	return nil
}

// EnsureWindowsBase automatically backs up the clean macOS game (if needed),
// downloads conversion patches (if needed), injects Windows data.win, and updates the -w backup.
func EnsureWindowsBase(game string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)
	displayName := GameDisplayName(game)
	defaultVer := GameDefaultVersion(game)
	winVer := defaultVer + "-w"

	appPath := GameAppPath(game)
	if _, err := os.Stat(appPath); err != nil {
		return fmt.Errorf("%s not found at %s", displayName, appPath)
	}

	// 1. Clean macOS backup if missing and app is not already Windows-patched.
	if FindCleanBackup(game) == nil && !IsWinPatched(appPath) {
		log(fmt.Sprintf("Step 1/3: Backing up original macOS %s...", displayName))
		if err := CreateBackupForGame(game, appPath, defaultVer, true, log); err != nil {
			return fmt.Errorf("automatic backup failed: %w", err)
		}
	} else {
		log(fmt.Sprintf("Step 1/3: Backup ready for %s.", displayName))
	}

	// 2. Download conversion patch(es) if data.win isn't already prepared.
	if _, exists := GameWinDataExists(game); !exists {
		log(fmt.Sprintf("Step 2/3: Downloading %s Windows conversion patch...", displayName))
		var err error
		if game == GameDeltarune {
			_, err = DownloadDeltarunePatchesAction("", "", log)
		} else {
			_, err = DownloadWindowsPatchAction("", "", log)
		}
		if err != nil {
			return err
		}
	} else {
		log(fmt.Sprintf("Step 2/3: %s Windows data.win already ready.", displayName))
	}

	// 3. Inject Windows data.win and update -w backup.
	log(fmt.Sprintf("Step 3/3: Activating Windows data.win in %s...", displayName))
	if err := InjectWindowsDataForGame(game, "", appPath, log); err != nil {
		return err
	}
	if err := CreateBackupForGame(game, appPath, winVer, true, log); err != nil {
		log(fmt.Sprintf("Warning: Windows data activated, but saving '%s' backup failed: %v", winVer, err))
	}
	log(fmt.Sprintf("%s is ready for Windows mods!", displayName))
	return nil
}

// InjectWindowsDataAction copies data.win into Undertale as game.ios.
func InjectWindowsDataAction(customWinData, customTargetApp string, log LogFunc) error {
	return InjectWindowsDataForGame(GameUndertale, customWinData, customTargetApp, log)
}

// InjectWindowsDataForGame copies generated Windows data.win file(s) into the macOS game app.
func InjectWindowsDataForGame(game, customWinData, customTargetApp string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	if game == GameDeltarune {
		winDir := ExpandPath(DefaultDeltaruneWindowsDir)
		if customWinData != "" {
			winDir = ExpandPath(customWinData)
		}
		appPath := FindDeltaruneApp(customTargetApp)
		resDir := filepath.Join(appPath, "Contents/Resources")
		injected := 0

		launcherWin := filepath.Join(winDir, "data.win")
		if _, err := os.Stat(launcherWin); err == nil {
			dst := filepath.Join(resDir, "game.ios")
			log(fmt.Sprintf("Injecting %s into %s...", launcherWin, dst))
			if err := CopyFile(launcherWin, dst, true); err != nil {
				return fmt.Errorf("error injecting Deltarune launcher data.win: %w", err)
			}
			injected++
		}

		entries, _ := os.ReadDir(winDir)
		for _, e := range entries {
			if !e.IsDir() || !strings.HasPrefix(e.Name(), "chapter") || !strings.HasSuffix(e.Name(), "_windows") {
				continue
			}
			num := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "chapter"), "_windows")
			src := filepath.Join(winDir, e.Name(), "data.win")
			if _, err := os.Stat(src); err != nil {
				continue
			}
			dst := filepath.Join(resDir, fmt.Sprintf("chapter%s_mac", num), "game.ios")
			log(fmt.Sprintf("Injecting %s into %s...", src, dst))
			if err := CopyFile(src, dst, true); err != nil {
				return fmt.Errorf("error injecting Deltarune chapter%s data.win: %w", num, err)
			}
			injected++
		}

		if injected == 0 {
			return fmt.Errorf("no Deltarune Windows data.win files found in %s", winDir)
		}
		markerPath := filepath.Join(resDir, "winpatchdetect")
		if err := os.WriteFile(markerPath, []byte("injected"), 0644); err != nil {
			return fmt.Errorf("failed to create winpatchdetect marker at %s: %w", markerPath, err)
		}
		log(fmt.Sprintf("Successfully injected %d Deltarune data.win file(s) into %s (marker: %s)!", injected, appPath, markerPath))
		return nil
	}

	winDataPath := FindWindowsDataPath(customWinData)
	if _, err := os.Stat(winDataPath); err != nil {
		return fmt.Errorf("Windows data file not found at %s", winDataPath)
	}

	targetApp := FindUndertaleApp(customTargetApp)
	targetGameIos := filepath.Join(targetApp, "Contents/Resources/game.ios")

	log(fmt.Sprintf("Injecting %s into %s...", winDataPath, targetGameIos))
	if err := CopyFile(winDataPath, targetGameIos, true); err != nil {
		return fmt.Errorf("error injecting Windows data.win: %w", err)
	}

	markerPath := filepath.Join(filepath.Dir(targetGameIos), "winpatchdetect")
	if err := os.WriteFile(markerPath, []byte("injected"), 0644); err != nil {
		return fmt.Errorf("failed to create winpatchdetect marker at %s: %w", markerPath, err)
	}

	log("Successfully injected Windows data.win into macOS Undertale as game.ios!")
	log("Tip: Create a backup now (e.g. '1.08-w') to easily switch back to Windows base.")
	return nil
}

// LaunchUndertale starts Undertale.
func LaunchUndertale(log LogFunc) error {
	return LaunchGame(GameUndertale, log)
}

// LaunchGame starts the specified game (Undertale or Deltarune).
func LaunchGame(game string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)
	displayName := GameDisplayName(game)
	appPath := GameAppPath(game)

	if _, err := os.Stat(appPath); err == nil {
		bsInResources := filepath.Join(appPath, "Contents/Resources/butterscotch")
		if fi, errBs := os.Stat(bsInResources); errBs == nil && !fi.IsDir() {
			_ = os.Chmod(bsInResources, 0755)
			log(fmt.Sprintf("Launching Butterscotch runner directly from %s...", bsInResources))
			cmd := exec.Command(bsInResources)
			cmd.Dir = filepath.Join(appPath, "Contents/Resources")
			return cmd.Start()
		}

		log(fmt.Sprintf("Launching %s app: %s", displayName, appPath))
		cmd := exec.Command("open", "-a", appPath)
		return cmd.Start()
	}

	appID := UndertaleAppID
	if game == GameDeltarune {
		appID = DeltaruneAppID
	}
	log(fmt.Sprintf("%s app not directly found, attempting steam://run/%s...", displayName, appID))
	cmd := exec.Command("open", "steam://run/"+appID)
	return cmd.Start()
}

// OpenFolder opens a folder in macOS Finder.
func OpenFolder(folderPath string) error {
	exp := ExpandPath(folderPath)
	_ = os.MkdirAll(exp, 0755)
	return exec.Command("open", exp).Start()
}

type patchManifestEntry struct {
	Key  string `json:"key"`
	Size int64  `json:"size"`
}

type patchBuildEntry struct {
	BuildID   string                        `json:"buildId"`
	UpdatedAt string                        `json:"updatedAt"`
	Patches   map[string]patchManifestEntry `json:"patches"`
}

type patchGameEntry struct {
	Name   string            `json:"name"`
	Builds []patchBuildEntry `json:"builds"`
}

func findCleanMacGameIOS(customSource string) (string, error) {
	if customSource != "" {
		exp := ExpandPath(customSource)
		if _, err := os.Stat(exp); err != nil {
			return "", fmt.Errorf("source game.ios not found at %s: %w", exp, err)
		}
		return exp, nil
	}

	var candidates []string
	if rec := FindCleanBackup(GameUndertale); rec != nil && rec.BackupPath != "" {
		bp := ExpandPath(rec.BackupPath)
		if strings.HasSuffix(bp, ".app") {
			candidates = append(candidates, filepath.Join(bp, "Contents/Resources/game.ios"))
		} else {
			candidates = append(candidates, filepath.Join(bp, "UNDERTALE.app/Contents/Resources/game.ios"))
		}
	}
	candidates = append(candidates,
		ExpandPath("~/UMMC/Backup/undertale1.08/UNDERTALE.app/Contents/Resources/game.ios"),
		filepath.Join(FindUndertaleApp(""), "Contents/Resources/game.ios"),
	)

	var foundWinPatched string
	for _, c := range candidates {
		if _, err := os.Stat(c); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(c), "winpatchdetect")); err == nil {
			if foundWinPatched == "" {
				foundWinPatched = c
			}
			continue
		}
		return c, nil
	}

	if foundWinPatched != "" {
		return "", fmt.Errorf("only found Windows-patched game.ios at %s; pass --source with a clean macOS game.ios or verify game files in Steam", foundWinPatched)
	}
	return "", errors.New("clean macOS Undertale game.ios not found (create a 1.08 backup or install Undertale via Steam)")
}

func fetchPatchManifest(client *http.Client) (map[string]patchGameEntry, error) {
	manifestURL := strings.TrimRight(PatchesBaseURL, "/") + "/info.json"
	resp, err := client.Get(manifestURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch patch manifest: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch patch manifest: HTTP %d %s", resp.StatusCode, resp.Status)
	}

	var manifest map[string]patchGameEntry
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("failed to parse patch manifest: %w", err)
	}
	return manifest, nil
}

func applyRemotePatch(client *http.Client, patchKey, srcPath, dstPath string) error {
	patchURL := strings.TrimRight(PatchesBaseURL, "/") + "/" + strings.TrimLeft(patchKey, "/")
	dstDir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory %s: %w", dstDir, err)
	}

	tmpPatch, err := os.CreateTemp("", "ummc-patch-*.xdelta")
	if err != nil {
		return fmt.Errorf("failed to create temp patch file: %w", err)
	}
	tmpPatchPath := tmpPatch.Name()
	defer os.Remove(tmpPatchPath)

	pResp, err := client.Get(patchURL)
	if err != nil {
		tmpPatch.Close()
		return fmt.Errorf("failed to download patch: %w", err)
	}
	if pResp.StatusCode != http.StatusOK {
		pResp.Body.Close()
		tmpPatch.Close()
		return fmt.Errorf("failed to download patch: HTTP %d %s", pResp.StatusCode, pResp.Status)
	}
	_, copyErr := io.Copy(tmpPatch, pResp.Body)
	pResp.Body.Close()
	tmpPatch.Close()
	if copyErr != nil {
		return fmt.Errorf("failed to save patch: %w", copyErr)
	}

	tmpData, err := os.CreateTemp(dstDir, "data.win.*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp output file: %w", err)
	}
	tmpDataPath := tmpData.Name()
	tmpData.Close()

	if err := CopyFile(srcPath, tmpDataPath, true); err != nil {
		os.Remove(tmpDataPath)
		return fmt.Errorf("failed to copy source %s: %w", srcPath, err)
	}

	if err := PatchFile(tmpDataPath, tmpPatchPath); err != nil {
		os.Remove(tmpDataPath)
		return err
	}

	_ = os.Chmod(tmpDataPath, 0644)
	if err := os.Rename(tmpDataPath, dstPath); err != nil {
		if cErr := CopyFile(tmpDataPath, dstPath, true); cErr != nil {
			os.Remove(tmpDataPath)
			return fmt.Errorf("failed to write %s: %w", dstPath, cErr)
		}
		os.Remove(tmpDataPath)
	}
	return nil
}

// DownloadWindowsPatchAction fetches a macOS->Windows xdelta3 patch from PatchesBaseURL
// and applies it to a clean macOS game.ios to produce ~/UMMC/windows/data.win.
func DownloadWindowsPatchAction(customSource, customBuildID string, log LogFunc) (string, error) {
	if log == nil {
		log = defaultLog
	}

	if _, err := findXdelta(); err != nil {
		return "", err
	}

	srcGameIos, err := findCleanMacGameIOS(customSource)
	if err != nil {
		return "", err
	}
	log(fmt.Sprintf("Using macOS game.ios source: %s", srcGameIos))

	client := &http.Client{Timeout: 5 * time.Minute}
	log(fmt.Sprintf("Fetching patch manifest from %s/info.json...", strings.TrimRight(PatchesBaseURL, "/")))
	manifest, err := fetchPatchManifest(client)
	if err != nil {
		return "", err
	}

	game, ok := manifest[UndertaleAppID]
	if !ok || len(game.Builds) == 0 {
		return "", fmt.Errorf("no patches found for Undertale (app ID %s) in manifest", UndertaleAppID)
	}

	candidates := prioritizeBuildID(game.Builds, GameSteamBuildID(GameUndertale), customBuildID, true)
	if len(candidates) == 0 {
		if customBuildID != "" {
			return "", fmt.Errorf("patch for Undertale build '%s' not found in manifest", customBuildID)
		}
		return "", errors.New("no 'main' patch entry found for Undertale in manifest")
	}

	dstPath := ExpandPath(DefaultWindowsDataPath)
	var lastErr error
	for _, build := range candidates {
		patchEntry := build.Patches["main"]
		log(fmt.Sprintf("Downloading and applying Undertale build %s patch (%d bytes)...", build.BuildID, patchEntry.Size))
		if err := applyRemotePatch(client, patchEntry.Key, srcGameIos, dstPath); err != nil {
			lastErr = fmt.Errorf("build %s patch did not apply: %w", build.BuildID, err)
			log(fmt.Sprintf("Warning: build %s failed (%v)", build.BuildID, err))
			continue
		}
		log(fmt.Sprintf("Successfully generated %s from macOS game.ios (build %s)!", dstPath, build.BuildID))
		return dstPath, nil
	}

	return "", fmt.Errorf("failed to patch game.ios with any available build: %w", lastErr)
}

type patchTarget struct {
	id    string
	entry patchManifestEntry
	src   string
	dst   string
}

// DownloadDeltarunePatchesAction fetches macOS->Windows xdelta3 patches for Deltarune
// and applies them to DELTARUNE.app's game.ios files into ~/UMMC/windows/deltarune/.
func DownloadDeltarunePatchesAction(customAppPath, customBuildID string, log LogFunc) (string, error) {
	if log == nil {
		log = defaultLog
	}

	if _, err := findXdelta(); err != nil {
		return "", err
	}

	appPath := FindDeltaruneApp(customAppPath)
	if customAppPath == "" && IsWinPatched(appPath) {
		if rec := FindCleanBackup(GameDeltarune); rec != nil && rec.BackupPath != "" {
			appPath = rec.BackupPath
		}
	}
	if _, err := os.Stat(appPath); err != nil {
		return "", fmt.Errorf("DELTARUNE.app not found at %s: %w", appPath, err)
	}
	if IsWinPatched(appPath) {
		return "", fmt.Errorf("DELTARUNE.app at %s already has Windows data injected and no clean macOS backup was found; pass --source with a clean DELTARUNE.app or verify game files", appPath)
	}
	log(fmt.Sprintf("Using DELTARUNE.app source: %s", appPath))

	client := &http.Client{Timeout: 5 * time.Minute}
	log(fmt.Sprintf("Fetching patch manifest from %s/info.json...", strings.TrimRight(PatchesBaseURL, "/")))
	manifest, err := fetchPatchManifest(client)
	if err != nil {
		return "", err
	}

	game, ok := manifest[DeltaruneAppID]
	if !ok || len(game.Builds) == 0 {
		return "", fmt.Errorf("no patches found for Deltarune (app ID %s) in manifest", DeltaruneAppID)
	}

	outDir := ExpandPath(DefaultDeltaruneWindowsDir)
	resourcesDir := filepath.Join(appPath, "Contents/Resources")

	orderedBuilds := prioritizeBuildID(game.Builds, GameSteamBuildID(GameDeltarune), customBuildID, false)
	var lastErr error
	matchedBuild := false
	for _, build := range orderedBuilds {
		matchedBuild = true

		var targets []patchTarget
		if entry, ok := build.Patches["launcher"]; ok {
			src := filepath.Join(resourcesDir, "game.ios")
			if _, err := os.Stat(src); err == nil {
				targets = append(targets, patchTarget{
					id:    "launcher",
					entry: entry,
					src:   src,
					dst:   filepath.Join(outDir, "data.win"),
				})
			}
		}
		var chapterIDs []string
		for id := range build.Patches {
			if strings.HasPrefix(id, "chapter") {
				chapterIDs = append(chapterIDs, id)
			}
		}
		sort.Strings(chapterIDs)
		for _, id := range chapterIDs {
			num := strings.TrimPrefix(id, "chapter")
			src := filepath.Join(resourcesDir, fmt.Sprintf("chapter%s_mac", num), "game.ios")
			if _, err := os.Stat(src); err == nil {
				targets = append(targets, patchTarget{
					id:    id,
					entry: build.Patches[id],
					src:   src,
					dst:   filepath.Join(outDir, fmt.Sprintf("chapter%s_windows", num), "data.win"),
				})
			}
		}

		if len(targets) == 0 {
			lastErr = fmt.Errorf("no matching local game.ios files found in %s for build %s", resourcesDir, build.BuildID)
			continue
		}

		// Try the first target to confirm this build matches the installed game.ios.
		first := targets[0]
		log(fmt.Sprintf("Trying Deltarune build %s (%s, %d bytes)...", build.BuildID, first.id, first.entry.Size))
		if err := applyRemotePatch(client, first.entry.Key, first.src, first.dst); err != nil {
			lastErr = fmt.Errorf("build %s (%s) did not apply: %w", build.BuildID, first.id, err)
			log(fmt.Sprintf("Warning: build %s (%s) failed (%v)", build.BuildID, first.id, err))
			continue
		}

		for _, t := range targets[1:] {
			log(fmt.Sprintf("Applying Deltarune build %s patch '%s' (%d bytes)...", build.BuildID, t.id, t.entry.Size))
			if err := applyRemotePatch(client, t.entry.Key, t.src, t.dst); err != nil {
				return "", fmt.Errorf("failed to patch Deltarune %s (build %s): %w", t.id, build.BuildID, err)
			}
		}

		log(fmt.Sprintf("Successfully generated %d Deltarune data.win file(s) in %s (build %s)!", len(targets), outDir, build.BuildID))
		return outDir, nil
	}

	if !matchedBuild && customBuildID != "" {
		return "", fmt.Errorf("patch for Deltarune build '%s' not found in manifest", customBuildID)
	}
	return "", fmt.Errorf("failed to patch Deltarune with any available build: %w", lastErr)
}

func prioritizeBuildID(builds []patchBuildEntry, installedID, requestedID string, requireMain bool) []patchBuildEntry {
	var preferred, rest []patchBuildEntry
	for _, b := range builds {
		if requireMain {
			if _, ok := b.Patches["main"]; !ok {
				continue
			}
		}
		if requestedID != "" {
			if b.BuildID == requestedID {
				preferred = append(preferred, b)
			}
			continue
		}
		if installedID != "" && b.BuildID == installedID {
			preferred = append(preferred, b)
		} else {
			rest = append(rest, b)
		}
	}
	return append(preferred, rest...)
}

// DownloadWindowsAction runs steamcmd to download the Windows depot of Undertale.
func DownloadWindowsAction(username string, outputWriter io.Writer, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}

	targetDir := ExpandPath("~/UMMC/windows/")
	_ = os.MkdirAll(targetDir, 0755)

	status := CheckSystemStatus()
	if !status.SteamcmdAvailable {
		return errors.New("steamcmd is not installed or not found in PATH. Install via 'brew install steamcmd'")
	}

	args := []string{
		"+@sSteamCmdForcePlatformType", "windows",
		"+force_install_dir", targetDir,
	}

	if username != "" {
		args = append(args, "+login", username)
	} else {
		args = append(args, "+login", "anonymous")
	}

	args = append(args, "+app_update", "391540", "validate", "+quit")

	log("Running SteamCMD for Undertale (App ID 391540)...")
	cmd := exec.Command(status.SteamcmdPath, args...)
	if outputWriter != nil {
		cmd.Stdout = outputWriter
		cmd.Stderr = outputWriter
	}

	return cmd.Run()
}

// LaunchSteamCMDInTerminal opens an interactive Terminal.app window to run SteamCMD directly.
// This works anywhere without relying on working directory or binary location (e.g. within a macOS .app).
func LaunchSteamCMDInTerminal(username string) error {
	targetDir := ExpandPath("~/UMMC/windows/")
	_ = os.MkdirAll(targetDir, 0755)

	loginArg := `+login ""`
	if username != "" {
		loginArg = fmt.Sprintf("+login %s", username)
	}

	shellCmd := fmt.Sprintf(
		`export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin"; clear; echo "=========================================="; echo " UMMC: Undertale Windows SteamCMD Downloader"; echo "=========================================="; if ! command -v steamcmd &> /dev/null; then echo "Error: steamcmd is not installed or not found in PATH."; echo "Please install steamcmd (brew install steamcmd) and try again."; echo ""; read -p "Press Enter to exit..."; exit 1; fi; echo "Downloading Undertale Windows depot into ~/UMMC/windows/..."; steamcmd +@sSteamCmdForcePlatformType windows +force_install_dir "%s" %s +app_update 391540 validate +quit; echo ""; echo "=========================================="; echo "Download complete! You can close this window."; echo "=========================================="; read -p "Press Enter to exit..."`,
		targetDir,
		loginArg,
	)

	// Escape double quotes and backslashes for AppleScript string literal
	escapedCmd := strings.ReplaceAll(shellCmd, `\`, `\\`)
	escapedCmd = strings.ReplaceAll(escapedCmd, `"`, `\"`)

	appleScript := fmt.Sprintf(`tell application "Terminal"
		activate
		do script "%s"
	end tell`, escapedCmd)

	cmd := exec.Command("osascript", "-e", appleScript)
	return cmd.Start()
}

// NukeAllDataAction wipes all UMMC data, mods, backups, windows files, database, and optionally deletes game files.
func NukeAllDataAction(deleteGameFiles bool, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}

	ummcDir := ExpandPath("~/UMMC")
	log(fmt.Sprintf("Nuking UMMC directory: %s...", ummcDir))
	if err := os.RemoveAll(ummcDir); err != nil {
		log(fmt.Sprintf("Warning: Failed to completely remove %s: %v", ummcDir, err))
	} else {
		log("Deleted ~/UMMC (all mods, backups, windows data, and database).")
	}

	if deleteGameFiles {
		gamePath := FindUndertaleApp("")
		if _, err := os.Stat(gamePath); err == nil {
			log(fmt.Sprintf("Deleting Undertale game files at: %s...", gamePath))
			if err := os.RemoveAll(gamePath); err != nil {
				log(fmt.Sprintf("Warning: Failed to delete game app at %s: %v", gamePath, err))
			} else {
				log("Deleted UNDERTALE.app from Steam directory. You can verify integrity or redownload in Steam.")
			}
		}
	}

	// Re-create empty base ~/UMMC directory and fresh DB
	_ = os.MkdirAll(ummcDir, 0755)
	if db, err := GetDB(); err == nil {
		db.Close()
	}

	log("Complete reset finished successfully!")
	return nil
}

// GetDefaultSplashImage searches for the official Undertale splash.png in backups, windows depot, and steam app.
func GetDefaultSplashImage() string {
	candidates := []string{
		"~/UMMC/Backup/undertale1.08/UNDERTALE.app/Contents/Resources/splash.png",
		"~/UMMC/Backup/undertale1.08-w/UNDERTALE.app/Contents/Resources/splash.png",
		"~/Library/Application Support/Steam/steamapps/common/Undertale/UNDERTALE.app/Contents/Resources/splash.png",
		"~/UMMC/windows/splash.png",
	}

	for _, c := range candidates {
		exp := ExpandPath(c)
		if _, err := os.Stat(exp); err == nil {
			return exp
		}
	}

	// Check any backup record directory
	if backups, err := GetBackups(); err == nil {
		for _, b := range backups {
			if b.BackupPath != "" {
				p := filepath.Join(ExpandPath(b.BackupPath), "Contents/Resources/splash.png")
				if _, err := os.Stat(p); err == nil {
					return p
				}
				p2 := filepath.Join(ExpandPath(b.BackupPath), "splash.png")
				if _, err := os.Stat(p2); err == nil {
					return p2
				}
			}
		}
	}

	return ""
}

// PatchBuildInfo describes a build available in the remote patch manifest.
type PatchBuildInfo struct {
	BuildID   string
	UpdatedAt string
	IsLatest  bool
}

// FormatVersionLabel formats a version ID with optional nickname and "(latest)" tag.
func FormatVersionLabel(version string, isLatest bool, nicknames map[string]string) string {
	clean := strings.TrimSuffix(strings.TrimSpace(version), "-w")
	var tags []string
	if nick := strings.TrimSpace(nicknames[clean]); nick != "" {
		tags = append(tags, nick)
	}
	if isLatest {
		tags = append(tags, "latest")
	}
	if len(tags) == 0 {
		return clean
	}
	return fmt.Sprintf("%s (%s)", clean, strings.Join(tags, ", "))
}

// ListAvailablePatchBuilds fetches info.json and returns all patch builds for the given game (newest first).
func ListAvailablePatchBuilds(game string) ([]PatchBuildInfo, error) {
	game = NormalizeGame(game)
	appID := UndertaleAppID
	if game == GameDeltarune {
		appID = DeltaruneAppID
	}
	client := &http.Client{Timeout: 30 * time.Second}
	manifest, err := fetchPatchManifest(client)
	if err != nil {
		return nil, err
	}
	entry, ok := manifest[appID]
	if !ok || len(entry.Builds) == 0 {
		return nil, fmt.Errorf("no patch builds found for %s", GameDisplayName(game))
	}
	var out []PatchBuildInfo
	for i, b := range entry.Builds {
		if game == GameUndertale {
			if _, hasMain := b.Patches["main"]; !hasMain {
				continue
			}
		}
		out = append(out, PatchBuildInfo{
			BuildID:   b.BuildID,
			UpdatedAt: b.UpdatedAt,
			IsLatest:  i == 0,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no compatible patch builds found for %s", GameDisplayName(game))
	}
	return out, nil
}

// GetDefaultSplashImageForGame searches for a game's default splash/cover image.
func GetDefaultSplashImageForGame(game string) string {
	game = NormalizeGame(game)
	if game == GameDeltarune {
		var candidates []string
		appPath := FindDeltaruneApp("")
		candidates = append(candidates,
			filepath.Join(appPath, "Contents/Resources/chapter1_mac/icon.png"),
			filepath.Join(appPath, "Contents/Resources/icon.png"),
		)
		if rec := FindCleanBackup(GameDeltarune); rec != nil && rec.BackupPath != "" {
			candidates = append(candidates,
				filepath.Join(ExpandPath(rec.BackupPath), "Contents/Resources/chapter1_mac/icon.png"),
				filepath.Join(ExpandPath(rec.BackupPath), "Contents/Resources/icon.png"),
			)
		}
		candidates = append(candidates,
			"~/UMMC/Backup/deltarune_vanilla/DELTARUNE.app/Contents/Resources/chapter1_mac/icon.png",
			filepath.Join(appPath, "Contents/Resources/splash.png"),
		)
		for _, c := range candidates {
			exp := ExpandPath(c)
			if _, err := os.Stat(exp); err == nil {
				return exp
			}
		}
		return ""
	}
	return GetDefaultSplashImage()
}

// GetModSplashImageForGame searches for a mod's custom splash image within its game folder.
func GetModSplashImageForGame(game, modName string) string {
	game = NormalizeGame(game)
	if modName == "" || strings.EqualFold(modName, "Vanilla") || strings.Contains(strings.ToLower(modName), "(original)") {
		return GetDefaultSplashImageForGame(game)
	}
	modDir := filepath.Join(ModsBaseDir(game), modName)
	for _, name := range []string{"splash.png", "splash.jpg", "splash.jpeg", "banner.png", "banner.jpg", "cover.png", "cover.jpg", "icon.png", "icon.jpg"} {
		cand := filepath.Join(modDir, name)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return GetDefaultSplashImageForGame(game)
}

// GetSaveSplashImageForGame finds the splash image for a save slot scoped to a game.
func GetSaveSplashImageForGame(game, saveName, modName string) string {
	game = NormalizeGame(game)
	if saveName != "" && modName != "" {
		saveDir := filepath.Join(SaveBaseDir(game), modName, saveName)
		for _, name := range []string{"splash.png", "screenshot.png", "cover.png", "icon.png"} {
			cand := filepath.Join(saveDir, name)
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}
	return GetModSplashImageForGame(game, modName)
}

// GetModSplashImage searches for an Undertale mod's custom splash/banner/cover/icon image.
func GetModSplashImage(modName string) string {
	if modName == "" || strings.EqualFold(modName, "Vanilla") || strings.EqualFold(modName, "Undertale (Original)") {
		return GetDefaultSplashImage()
	}

	modDir := filepath.Join(ExpandPath("~/UMMC/mods"), modName)
	splashCandidates := []string{
		filepath.Join(modDir, "splash.png"),
		filepath.Join(modDir, "splash.jpg"),
		filepath.Join(modDir, "splash.jpeg"),
		filepath.Join(modDir, "banner.png"),
		filepath.Join(modDir, "banner.jpg"),
		filepath.Join(modDir, "cover.png"),
		filepath.Join(modDir, "cover.jpg"),
		filepath.Join(modDir, "icon.png"),
		filepath.Join(modDir, "icon.jpg"),
	}

	for _, cand := range splashCandidates {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}

	return GetDefaultSplashImage()
}

// GetSaveSplashImage finds the splash image for a save slot based on its associated mod.
func GetSaveSplashImage(saveName, modName string) string {
	// First check if save folder itself has a custom splash or screenshot
	if saveName != "" && modName != "" {
		saveDir := filepath.Join(ExpandPath("~/UMMC/saves"), modName, saveName)
		saveCandidates := []string{
			filepath.Join(saveDir, "splash.png"),
			filepath.Join(saveDir, "screenshot.png"),
			filepath.Join(saveDir, "cover.png"),
			filepath.Join(saveDir, "icon.png"),
		}
		for _, cand := range saveCandidates {
			if _, err := os.Stat(cand); err == nil {
				return cand
			}
		}
	}

	// Fallback to the mod's splash image (which falls back to default Undertale splash)
	return GetModSplashImage(modName)
}

// ResolveButterscotchURL determines the download URL and architecture name based on system or input.
func ResolveButterscotchURL(arch string) (string, string) {
	cleanArch := strings.ToLower(strings.TrimSpace(arch))
	if cleanArch == "" || cleanArch == "auto" {
		if runtime.GOARCH == "arm64" {
			cleanArch = "arm64"
		} else {
			cleanArch = "x86_64"
		}
	}

	if cleanArch == "arm64" || cleanArch == "aarch64" || strings.Contains(cleanArch, "arm") || strings.Contains(cleanArch, "apple") || strings.Contains(cleanArch, "silicon") {
		return ButterscotchArm64URL, "arm64"
	}
	return ButterscotchX86_64URL, "x86_64"
}

// DownloadButterscotchRuntime downloads and extracts the Butterscotch GameMaker runner archive for the specified arch.
func DownloadButterscotchRuntime(arch, customTargetDir, customURL string, log LogFunc) (string, error) {
	if log == nil {
		log = defaultLog
	}

	targetDir := DefaultButterscotchDir
	if customTargetDir != "" {
		targetDir = customTargetDir
	}
	targetDir = ExpandPath(targetDir)

	downloadURL, resolvedArch := ResolveButterscotchURL(arch)
	if customURL != "" {
		downloadURL = customURL
	}

	log(fmt.Sprintf("Preparing Butterscotch runner (%s)...", resolvedArch))
	log(fmt.Sprintf("Download URL: %s", downloadURL))

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create target directory %s: %w", targetDir, err)
	}

	urlsToTry := []string{downloadURL}
	if customURL == "" {
		// Fallback candidate URLs in case GitHub workflow path was renamed
		if resolvedArch == "arm64" {
			urlsToTry = append(urlsToTry,
				"https://nightly.link/ButterscotchRunner/Butterscotch/workflows/build-macos/main/butterscotch-appkit-macos-arm64.zip",
				"https://nightly.link/ButterscotchRunner/Butterscotch/workflows/build-macos.yml/main/butterscotch-appkit-macos-arm64.zip",
			)
		} else {
			urlsToTry = append(urlsToTry,
				"https://nightly.link/ButterscotchRunner/Butterscotch/workflows/build-macos/main/butterscotch-appkit-macos-x86_64.zip",
				"https://nightly.link/ButterscotchRunner/Butterscotch/workflows/build-macos.yml/main/butterscotch-appkit-macos-x86_64.zip",
			)
		}
	}

	var resp *http.Response
	var lastErr error
	client := &http.Client{
		Timeout: 5 * time.Minute,
	}

	for _, tryURL := range urlsToTry {
		req, err := http.NewRequest("GET", tryURL, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "UMMC-Undertale-Mod-Manager/1.0")

		r, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if r.StatusCode == http.StatusOK {
			resp = r
			downloadURL = tryURL
			break
		}
		r.Body.Close()
		lastErr = fmt.Errorf("HTTP %d: %s", r.StatusCode, r.Status)
	}

	if resp == nil {
		return "", fmt.Errorf("failed to download Butterscotch from %s: %w", downloadURL, lastErr)
	}
	defer resp.Body.Close()

	tmpZip, err := os.CreateTemp("", "butterscotch-*.zip")
	if err != nil {
		return "", fmt.Errorf("failed to create temporary download file: %w", err)
	}
	defer os.Remove(tmpZip.Name())
	defer tmpZip.Close()

	log("Downloading Butterscotch archive...")
	written, err := io.Copy(tmpZip, resp.Body)
	if err != nil {
		return "", fmt.Errorf("error saving download archive: %w", err)
	}
	log(fmt.Sprintf("Download finished (%d bytes).", written))

	log(fmt.Sprintf("Extracting files to %s...", targetDir))
	if err := extractZipArchive(tmpZip.Name(), targetDir, log); err != nil {
		return "", fmt.Errorf("failed to extract Butterscotch archive: %w", err)
	}

	log(fmt.Sprintf("Successfully installed Butterscotch runtime to %s!", targetDir))
	return targetDir, nil
}

// ExtractModZip extracts a mod .zip archive to a temporary folder and returns
// the extracted root (unwrapping a single top-level directory if present) and cleanup temp dir.
func ExtractModZip(zipPath string, log LogFunc) (string, string, error) {
	if log == nil {
		log = defaultLog
	}
	tmpDir, err := os.MkdirTemp("", "ummc-mod-zip-*")
	if err != nil {
		return "", "", fmt.Errorf("failed to create temp folder: %w", err)
	}
	if err := extractZipArchive(zipPath, tmpDir, log); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", "", err
	}
	// Unwrap single top-level folder (ignoring macOS metadata entries).
	entries, err := os.ReadDir(tmpDir)
	if err == nil {
		var real []os.DirEntry
		for _, e := range entries {
			if e.Name() == "__MACOSX" || e.Name() == ".DS_Store" {
				continue
			}
			real = append(real, e)
		}
		if len(real) == 1 && real[0].IsDir() {
			return filepath.Join(tmpDir, real[0].Name()), tmpDir, nil
		}
	}
	return tmpDir, tmpDir, nil
}

func extractZipArchive(zipPath, destDir string, log LogFunc) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("failed to open zip file: %w", err)
	}
	defer r.Close()

	destDir = filepath.Clean(destDir)

	for _, f := range r.File {
		cleanName := filepath.Clean(f.Name)
		targetPath := filepath.Join(destDir, cleanName)

		// Security check: Zip Slip prevention
		if !strings.HasPrefix(targetPath, destDir+string(filepath.Separator)) && targetPath != destDir {
			return fmt.Errorf("illegal path in zip archive: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, 0755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("failed to read zip entry %s: %w", f.Name, err)
		}

		mode := f.Mode()
		if mode.Perm() == 0 {
			mode = 0644
		}
		nameLower := strings.ToLower(f.Name)
		if strings.Contains(nameLower, "macos") || strings.HasSuffix(nameLower, "butterscotch") || strings.HasSuffix(nameLower, "mac_runner") || mode&0111 != 0 {
			mode = 0755
		}

		outFile, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return fmt.Errorf("failed to create destination file %s: %w", targetPath, err)
		}

		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return fmt.Errorf("failed to write %s: %w", targetPath, err)
		}

		_ = os.Chmod(targetPath, mode)
	}

	return nil
}
