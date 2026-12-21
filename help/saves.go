package help

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// SaveInfoFileName is the metadata filename stored alongside save files.
const SaveInfoFileName = "ummc_save_info.json"

// ActiveSaveInfo represents the metadata stored in ummc_save_info.json.
type ActiveSaveInfo struct {
	Name    string    `json:"name"`
	ModName string    `json:"mod_name"`
	Game    string    `json:"game,omitempty"`
	SavedAt time.Time `json:"saved_at,omitempty"`
}

// SaveRecord represents a saved game slot associated with a mod (or "Vanilla").
type SaveRecord struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	ModName   string    `json:"mod_name"`
	Game      string    `json:"game"`
	Path      string    `json:"path"`
	CreatedAt time.Time `json:"created_at"`
}

// GetUndertaleSaveDir returns the active Undertale save directory on macOS.
func GetUndertaleSaveDir() string {
	return GameSaveDir(GameUndertale)
}

// SaveBaseDir returns the root directory where stored saves for a game live.
func SaveBaseDir(game string) string {
	if NormalizeGame(game) == GameDeltarune {
		return ExpandPath("~/UMMC/saves/deltarune")
	}
	return ExpandPath("~/UMMC/saves")
}

// WriteSaveInfo writes the metadata JSON file into the specified directory.
func WriteSaveInfo(dir, name, modName string) error {
	return WriteSaveInfoForGame(GameUndertale, dir, name, modName)
}

// WriteSaveInfoForGame writes the metadata JSON file into the specified directory for a game.
func WriteSaveInfoForGame(game, dir, name, modName string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	info := ActiveSaveInfo{
		Name:    name,
		ModName: modName,
		Game:    NormalizeGame(game),
		SavedAt: time.Now(),
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, SaveInfoFileName), data, 0644)
}

// GetActiveSaveInfo reads the metadata of the currently active Undertale save if present.
func GetActiveSaveInfo() (*ActiveSaveInfo, error) {
	return GetActiveSaveInfoForGame(GameUndertale)
}

// GetActiveSaveInfoForGame reads the metadata of the currently active save for the specified game.
func GetActiveSaveInfoForGame(game string) (*ActiveSaveInfo, error) {
	infoPath := filepath.Join(GameSaveDir(game), SaveInfoFileName)
	data, err := os.ReadFile(infoPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var info ActiveSaveInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	info.Game = NormalizeGame(game)
	return &info, nil
}

// HasActiveSaveFiles checks if the active Undertale save directory contains actual game save files.
func HasActiveSaveFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == ".DS_Store" || name == SaveInfoFileName {
			continue
		}
		return true
	}
	return false
}

// clearDir removes all files and subdirectories within a directory.
func clearDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// initSavesTable ensures the saves table exists with the game column and unique index.
func initSavesTable() error {
	db, err := GetDB()
	if err != nil {
		return err
	}
	defer db.Close()

	query := `
	CREATE TABLE IF NOT EXISTS saves (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		game TEXT NOT NULL DEFAULT 'undertale',
		name TEXT NOT NULL,
		mod_name TEXT NOT NULL,
		path TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(game, name, mod_name)
	);
	`
	if _, err = db.Exec(query); err != nil {
		return err
	}

	// Migrate legacy saves table that lacked the game column / UNIQUE(game, name, mod_name).
	var hasGame bool
	rows, err := db.Query("PRAGMA table_info(saves)")
	if err == nil {
		for rows.Next() {
			var cid int
			var colName, colType string
			var notNull, pk int
			var dflt sql.NullString
			if err := rows.Scan(&cid, &colName, &colType, &notNull, &dflt, &pk); err == nil && colName == "game" {
				hasGame = true
			}
		}
		rows.Close()
	}
	if !hasGame {
		migrate := `
		ALTER TABLE saves RENAME TO saves_legacy;
		CREATE TABLE saves (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			game TEXT NOT NULL DEFAULT 'undertale',
			name TEXT NOT NULL,
			mod_name TEXT NOT NULL,
			path TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(game, name, mod_name)
		);
		INSERT INTO saves (id, game, name, mod_name, path, created_at)
		SELECT id, 'undertale', name, mod_name, path, created_at FROM saves_legacy;
		DROP TABLE saves_legacy;
		`
		if _, err := db.Exec(migrate); err != nil {
			return err
		}
	}
	return nil
}

// AutoSaveCurrentGame saves whatever Undertale save is currently active before loading a new one.
func AutoSaveCurrentGame(log LogFunc) error {
	return AutoSaveCurrentGameForGame(GameUndertale, log)
}

// AutoSaveCurrentGameForGame saves whatever save is currently active for the given game.
func AutoSaveCurrentGameForGame(game string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	activeDir := GameSaveDir(game)
	if !HasActiveSaveFiles(activeDir) {
		return nil
	}

	info, err := GetActiveSaveInfoForGame(game)
	if err != nil {
		log(fmt.Sprintf("Warning: Failed to read active save info: %v", err))
	}

	var saveName, modName string
	if info != nil && info.Name != "" {
		saveName = info.Name
		modName = info.ModName
		if modName == "" {
			modName = "Vanilla"
		}
		log(fmt.Sprintf("Auto-saving active game progress to '%s' (mod: %s)...", saveName, modName))
	} else {
		saveName = fmt.Sprintf("autosave_%s", time.Now().Format("20060102_150405"))
		modName = "Vanilla"
		log(fmt.Sprintf("Detected untracked active save files. Auto-saving as '%s' (mod: %s)...", saveName, modName))
	}

	_, err = SaveCurrentGameForGame(game, saveName, modName, true, log)
	return err
}

// SaveCurrentGame copies the active Undertale save files into a named save slot.
func SaveCurrentGame(saveName, modName string, force bool, log LogFunc) (*SaveRecord, error) {
	return SaveCurrentGameForGame(GameUndertale, saveName, modName, force, log)
}

// SaveCurrentGameForGame copies the active save files for a game into a named save slot.
func SaveCurrentGameForGame(game, saveName, modName string, force bool, log LogFunc) (*SaveRecord, error) {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	if saveName == "" {
		return nil, fmt.Errorf("save name cannot be empty")
	}
	if modName == "" {
		modName = "Vanilla"
	}

	srcDir := GameSaveDir(game)
	if _, err := os.Stat(srcDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("active %s save directory not found at %s", GameDisplayName(game), srcDir)
	}

	if err := WriteSaveInfoForGame(game, srcDir, saveName, modName); err != nil {
		log(fmt.Sprintf("Warning: Failed to write save metadata to active directory: %v", err))
	}

	destDir := filepath.Join(SaveBaseDir(game), modName, saveName)
	log(fmt.Sprintf("Saving current %s game as '%s' for mod '%s'...", GameDisplayName(game), saveName, modName))

	if err := CopyDir(srcDir, destDir, force); err != nil {
		return nil, fmt.Errorf("failed to copy save files: %w", err)
	}

	_ = WriteSaveInfoForGame(game, destDir, saveName, modName)

	if err := initSavesTable(); err != nil {
		return nil, fmt.Errorf("failed to initialize saves table: %w", err)
	}

	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	query := `
	INSERT INTO saves (game, name, mod_name, path) VALUES (?, ?, ?, ?)
	ON CONFLICT(game, name, mod_name) DO UPDATE SET path = excluded.path, created_at = CURRENT_TIMESTAMP;
	`
	res, err := db.Exec(query, game, saveName, modName, destDir)
	if err != nil {
		return nil, fmt.Errorf("failed to update saves database: %w", err)
	}

	id, _ := res.LastInsertId()
	log(fmt.Sprintf("Successfully saved '%s' for mod '%s'!", saveName, modName))

	return &SaveRecord{
		ID:        int(id),
		Name:      saveName,
		ModName:   modName,
		Game:      game,
		Path:      destDir,
		CreatedAt: time.Now(),
	}, nil
}

// LoadSave auto-saves the active Undertale game and restores a saved slot.
func LoadSave(saveName, modName string, log LogFunc) error {
	return LoadSaveForGame(GameUndertale, saveName, modName, log)
}

// LoadSaveForGame auto-saves the active game and restores a saved slot for the specified game.
func LoadSaveForGame(game, saveName, modName string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	if modName == "" {
		modName = "Vanilla"
	}

	srcDir := filepath.Join(SaveBaseDir(game), modName, saveName)
	if _, err := os.Stat(srcDir); os.IsNotExist(err) {
		return fmt.Errorf("save '%s' for mod '%s' not found at %s", saveName, modName, srcDir)
	}

	if err := AutoSaveCurrentGameForGame(game, log); err != nil {
		log(fmt.Sprintf("Warning: Auto-saving current game before load encountered an error: %v", err))
	}

	targetDir := GameSaveDir(game)
	log(fmt.Sprintf("Loading save '%s' (mod: %s) into %s...", saveName, modName, GameDisplayName(game)))

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return fmt.Errorf("failed to create %s save directory: %w", GameDisplayName(game), err)
	}

	if err := clearDir(targetDir); err != nil {
		return fmt.Errorf("failed to clean active save directory: %w", err)
	}

	if err := CopyDir(srcDir, targetDir, true); err != nil {
		return fmt.Errorf("failed to restore save files: %w", err)
	}

	if err := WriteSaveInfoForGame(game, targetDir, saveName, modName); err != nil {
		log(fmt.Sprintf("Warning: Failed to update active save metadata: %v", err))
	}

	log(fmt.Sprintf("Successfully loaded save '%s' for mod '%s'!", saveName, modName))
	return nil
}

// CopySaveAndChangeMod creates a duplicate of an existing Undertale save and associates it with a new mod.
func CopySaveAndChangeMod(saveName, currentModName, newSaveName, newModName string, log LogFunc) (*SaveRecord, error) {
	return CopySaveAndChangeModForGame(GameUndertale, saveName, currentModName, newSaveName, newModName, log)
}

// CopySaveAndChangeModForGame duplicates a save slot for a game and optionally changes its mod.
func CopySaveAndChangeModForGame(game, saveName, currentModName, newSaveName, newModName string, log LogFunc) (*SaveRecord, error) {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	if currentModName == "" {
		currentModName = "Vanilla"
	}
	if newModName == "" {
		newModName = "Vanilla"
	}
	if newSaveName == "" {
		newSaveName = saveName
	}

	srcDir := filepath.Join(SaveBaseDir(game), currentModName, saveName)
	if _, err := os.Stat(srcDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("source save '%s' for mod '%s' not found at %s", saveName, currentModName, srcDir)
	}

	destDir := filepath.Join(SaveBaseDir(game), newModName, newSaveName)
	log(fmt.Sprintf("Copying save '%s' (mod: %s) to '%s' (mod: %s)...", saveName, currentModName, newSaveName, newModName))

	if err := CopyDir(srcDir, destDir, true); err != nil {
		return nil, fmt.Errorf("failed to duplicate save directory: %w", err)
	}

	if err := WriteSaveInfoForGame(game, destDir, newSaveName, newModName); err != nil {
		log(fmt.Sprintf("Warning: Failed to write save metadata in copy: %v", err))
	}

	if err := initSavesTable(); err != nil {
		return nil, fmt.Errorf("failed to initialize saves table: %w", err)
	}

	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	query := `
	INSERT INTO saves (game, name, mod_name, path) VALUES (?, ?, ?, ?)
	ON CONFLICT(game, name, mod_name) DO UPDATE SET path = excluded.path, created_at = CURRENT_TIMESTAMP;
	`
	res, err := db.Exec(query, game, newSaveName, newModName, destDir)
	if err != nil {
		return nil, fmt.Errorf("failed to register copied save in database: %w", err)
	}

	id, _ := res.LastInsertId()
	log(fmt.Sprintf("Successfully copied save to '%s' under mod '%s'!", newSaveName, newModName))

	return &SaveRecord{
		ID:        int(id),
		Name:      newSaveName,
		ModName:   newModName,
		Game:      game,
		Path:      destDir,
		CreatedAt: time.Now(),
	}, nil
}

// DeleteSave removes an Undertale save slot from disk and database.
func DeleteSave(saveName, modName string, log LogFunc) error {
	return DeleteSaveForGame(GameUndertale, saveName, modName, log)
}

// DeleteSaveForGame removes a save slot for the specified game from disk and database.
func DeleteSaveForGame(game, saveName, modName string, log LogFunc) error {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	if modName == "" {
		modName = "Vanilla"
	}

	saveDir := filepath.Join(SaveBaseDir(game), modName, saveName)
	log(fmt.Sprintf("Deleting save '%s' for mod '%s'...", saveName, modName))

	if err := os.RemoveAll(saveDir); err != nil {
		log(fmt.Sprintf("Warning: Failed to delete save directory %s: %v", saveDir, err))
	} else {
		log(fmt.Sprintf("Deleted save folder: %s", saveDir))
	}

	if err := initSavesTable(); err == nil {
		if db, errDB := GetDB(); errDB == nil {
			defer db.Close()
			_, _ = db.Exec("DELETE FROM saves WHERE game = ? AND name = ? AND mod_name = ?", game, saveName, modName)
		}
	}

	if info, err := GetActiveSaveInfoForGame(game); err == nil && info != nil {
		if info.Name == saveName && info.ModName == modName {
			_ = os.Remove(filepath.Join(GameSaveDir(game), SaveInfoFileName))
		}
	}

	log(fmt.Sprintf("Successfully removed save '%s' (mod: %s)!", saveName, modName))
	return nil
}

// GetSaves returns Undertale save records, optionally filtered by mod name (pass "" for all).
func GetSaves(filterMod string) ([]SaveRecord, error) {
	return GetSavesForGame(GameUndertale, filterMod)
}

// GetSavesForGame returns save records for a game, optionally filtered by mod name.
func GetSavesForGame(game, filterMod string) ([]SaveRecord, error) {
	if err := initSavesTable(); err != nil {
		return nil, err
	}
	game = NormalizeGame(game)

	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var rows *sql.Rows
	if filterMod != "" {
		rows, err = db.Query(`SELECT id, game, name, mod_name, path, created_at FROM saves WHERE game = ? AND mod_name = ? ORDER BY created_at DESC`, game, filterMod)
	} else {
		rows, err = db.Query(`SELECT id, game, name, mod_name, path, created_at FROM saves WHERE game = ? ORDER BY mod_name ASC, created_at DESC`, game)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []SaveRecord
	for rows.Next() {
		var rec SaveRecord
		if err := rows.Scan(&rec.ID, &rec.Game, &rec.Name, &rec.ModName, &rec.Path, &rec.CreatedAt); err != nil {
			continue
		}
		records = append(records, rec)
	}

	return records, nil
}

// GetSaveByID returns a save record by its database ID.
func GetSaveByID(id int) (*SaveRecord, error) {
	if err := initSavesTable(); err != nil {
		return nil, err
	}
	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var rec SaveRecord
	err = db.QueryRow("SELECT id, game, name, mod_name, path, created_at FROM saves WHERE id = ?", id).
		Scan(&rec.ID, &rec.Game, &rec.Name, &rec.ModName, &rec.Path, &rec.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// GetSaveByNameAndMod returns an Undertale save record by name and mod name.
func GetSaveByNameAndMod(name, modName string) (*SaveRecord, error) {
	if err := initSavesTable(); err != nil {
		return nil, err
	}
	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	if modName == "" {
		modName = "Vanilla"
	}

	var rec SaveRecord
	err = db.QueryRow("SELECT id, game, name, mod_name, path, created_at FROM saves WHERE game = ? AND name = ? AND mod_name = ?", GameUndertale, name, modName).
		Scan(&rec.ID, &rec.Game, &rec.Name, &rec.ModName, &rec.Path, &rec.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// GetSaveByNameOrID looks up a save by ID or by name + optional mod filter.
func GetSaveByNameOrID(nameOrID, modName string) (*SaveRecord, error) {
	if modName == "" {
		modName = "Vanilla"
	}
	if id, err := strconv.Atoi(nameOrID); err == nil {
		if rec, errRec := GetSaveByID(id); errRec == nil && rec != nil {
			return rec, nil
		}
	}
	return GetSaveByNameAndMod(nameOrID, modName)
}

// CreateEmptySave initializes a fresh, empty Undertale save slot for a mod.
func CreateEmptySave(saveName, modName string, log LogFunc) (*SaveRecord, error) {
	return CreateEmptySaveForGame(GameUndertale, saveName, modName, log)
}

// CreateEmptySaveForGame initializes a fresh, empty save slot for a game and mod.
func CreateEmptySaveForGame(game, saveName, modName string, log LogFunc) (*SaveRecord, error) {
	if log == nil {
		log = defaultLog
	}
	game = NormalizeGame(game)

	if saveName == "" {
		return nil, fmt.Errorf("save name cannot be empty")
	}
	if modName == "" {
		modName = "Vanilla"
	}

	destDir := filepath.Join(SaveBaseDir(game), modName, saveName)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create save directory: %w", err)
	}

	if err := WriteSaveInfoForGame(game, destDir, saveName, modName); err != nil {
		return nil, fmt.Errorf("failed to write save metadata: %w", err)
	}

	if err := initSavesTable(); err != nil {
		return nil, fmt.Errorf("failed to initialize saves table: %w", err)
	}

	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	query := `
	INSERT INTO saves (game, name, mod_name, path) VALUES (?, ?, ?, ?)
	ON CONFLICT(game, name, mod_name) DO UPDATE SET path = excluded.path, created_at = CURRENT_TIMESTAMP;
	`
	res, err := db.Exec(query, game, saveName, modName, destDir)
	if err != nil {
		return nil, fmt.Errorf("failed to update saves database: %w", err)
	}

	id, _ := res.LastInsertId()
	log(fmt.Sprintf("Initialized fresh save slot '%s' for mod '%s'.", saveName, modName))

	return &SaveRecord{
		ID:        int(id),
		Name:      saveName,
		ModName:   modName,
		Game:      game,
		Path:      destDir,
		CreatedAt: time.Now(),
	}, nil
}

// GetMostRecentSave returns the most recent save record for a specific Undertale mod.
func GetMostRecentSave(modName string) (*SaveRecord, error) {
	if err := initSavesTable(); err != nil {
		return nil, err
	}
	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	if modName == "" {
		modName = "Vanilla"
	}

	var rec SaveRecord
	err = db.QueryRow("SELECT id, game, name, mod_name, path, created_at FROM saves WHERE game = ? AND mod_name = ? ORDER BY created_at DESC LIMIT 1", GameUndertale, modName).
		Scan(&rec.ID, &rec.Game, &rec.Name, &rec.ModName, &rec.Path, &rec.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}


