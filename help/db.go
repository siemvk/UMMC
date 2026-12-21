package help

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// GetDB opens or creates the SQLite database at ~/UMMC/ummc.db and initializes tables.
func GetDB() (*sql.DB, error) {
	dbPath := ExpandPath("~/UMMC/ummc.db")

	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory for database: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database at %s: %w", dbPath, err)
	}

	if err := initSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize database schema: %w", err)
	}

	return db, nil
}

func initSchema(db *sql.DB) error {
	query := `
	CREATE TABLE IF NOT EXISTS backups (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		version TEXT NOT NULL,
		app_path TEXT NOT NULL,
		backup_path TEXT NOT NULL,
		game TEXT NOT NULL DEFAULT 'undertale',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS mods (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		base TEXT NOT NULL,
		name TEXT NOT NULL,
		maker TEXT NOT NULL,
		game TEXT NOT NULL DEFAULT 'undertale',
		use_vanilla_saves INTEGER DEFAULT 0,
		install_to_app_root INTEGER DEFAULT 0,
		use_butterscotch INTEGER DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS version_nicknames (
		game TEXT NOT NULL,
		version TEXT NOT NULL,
		nickname TEXT NOT NULL,
		PRIMARY KEY (game, version)
	);
	`
	_, err := db.Exec(query)
	if err != nil {
		return err
	}
	// Migrations for existing tables
	_, _ = db.Exec("ALTER TABLE backups ADD COLUMN game TEXT NOT NULL DEFAULT 'undertale'")
	_, _ = db.Exec("ALTER TABLE mods ADD COLUMN game TEXT NOT NULL DEFAULT 'undertale'")
	_, _ = db.Exec("ALTER TABLE mods ADD COLUMN use_vanilla_saves INTEGER DEFAULT 0")
	_, _ = db.Exec("ALTER TABLE mods ADD COLUMN install_to_app_root INTEGER DEFAULT 0")
	_, _ = db.Exec("ALTER TABLE mods ADD COLUMN use_butterscotch INTEGER DEFAULT 0")
	return nil
}

type BackupRecord struct {
	ID         int       `json:"id"`
	Version    string    `json:"version"`
	AppPath    string    `json:"app_path"`
	BackupPath string    `json:"backup_path"`
	Game       string    `json:"game"`
	CreatedAt  time.Time `json:"created_at"`
}

// GetBackupByVersionOrId queries the database for a backup by ID if provided, otherwise by version.
func GetBackupByVersionOrId(version string, id string) (*BackupRecord, error) {
	return GetBackupByVersionOrIdForGame("", version, id)
}

// GetBackupByVersionOrIdForGame queries the database for a backup scoped to a game ("" = any).
func GetBackupByVersionOrIdForGame(game, version, id string) (*BackupRecord, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var query string
	var args []interface{}

	if id != "" {
		query = `SELECT id, version, app_path, backup_path, COALESCE(game, 'undertale'), created_at FROM backups WHERE id = ? LIMIT 1`
		args = []interface{}{id}
	} else if version != "" {
		if game != "" {
			query = `SELECT id, version, app_path, backup_path, COALESCE(game, 'undertale'), created_at FROM backups WHERE game = ? AND version = ? ORDER BY id DESC LIMIT 1`
			args = []interface{}{NormalizeGame(game), version}
		} else {
			query = `SELECT id, version, app_path, backup_path, COALESCE(game, 'undertale'), created_at FROM backups WHERE version = ? ORDER BY id DESC LIMIT 1`
			args = []interface{}{version}
		}
	} else {
		return nil, fmt.Errorf("neither id nor version provided")
	}

	row := db.QueryRow(query, args...)
	var rec BackupRecord
	if err := row.Scan(&rec.ID, &rec.Version, &rec.AppPath, &rec.BackupPath, &rec.Game, &rec.CreatedAt); err != nil {
		return nil, err
	}
	rec.Game = NormalizeGame(rec.Game)
	return &rec, nil
}

// GetBackups returns all backup records ordered by newest first.
func GetBackups() ([]BackupRecord, error) {
	return GetBackupsForGame("")
}

// GetBackupsForGame returns backup records for a specific game ("" = all).
func GetBackupsForGame(game string) ([]BackupRecord, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var rows *sql.Rows
	if game != "" {
		rows, err = db.Query(`SELECT id, version, app_path, backup_path, COALESCE(game, 'undertale'), created_at FROM backups WHERE game = ? ORDER BY id DESC`, NormalizeGame(game))
	} else {
		rows, err = db.Query(`SELECT id, version, app_path, backup_path, COALESCE(game, 'undertale'), created_at FROM backups ORDER BY id DESC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []BackupRecord
	for rows.Next() {
		var rec BackupRecord
		if err := rows.Scan(&rec.ID, &rec.Version, &rec.AppPath, &rec.BackupPath, &rec.Game, &rec.CreatedAt); err != nil {
			continue
		}
		rec.Game = NormalizeGame(rec.Game)
		records = append(records, rec)
	}
	return records, nil
}

type ModRecord struct {
	ID               int    `json:"id"`
	Base             string `json:"base"`
	Name             string `json:"name"`
	Maker            string `json:"maker"`
	Game             string `json:"game"`
	UseVanillaSaves  bool   `json:"use_vanilla_saves"`
	InstallToAppRoot bool   `json:"install_to_app_root"`
	UseButterscotch  bool   `json:"use_butterscotch"`
}

// AddMod inserts a new Undertale mod record into the database and returns the generated ID.
func AddMod(base, name, maker string, useVanillaSaves, installToAppRoot, useButterscotch bool) (int64, error) {
	return AddModForGame(GameUndertale, base, name, maker, useVanillaSaves, installToAppRoot, useButterscotch)
}

// AddModForGame inserts a new mod record for the given game into the database.
func AddModForGame(game, base, name, maker string, useVanillaSaves, installToAppRoot, useButterscotch bool) (int64, error) {
	db, err := GetDB()
	if err != nil {
		return 0, err
	}
	defer db.Close()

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

	res, err := db.Exec("INSERT INTO mods (game, base, name, maker, use_vanilla_saves, install_to_app_root, use_butterscotch) VALUES (?, ?, ?, ?, ?, ?, ?)", NormalizeGame(game), base, name, maker, vanillaSavesInt, rootModeInt, butterscotchInt)
	if err != nil {
		return 0, fmt.Errorf("failed to insert mod into database: %w", err)
	}

	return res.LastInsertId()
}

// GetMods returns all mod records ordered by newest first.
func GetMods() ([]ModRecord, error) {
	return GetModsForGame("")
}

// GetModsForGame returns mod records for a specific game ("" = all).
func GetModsForGame(game string) ([]ModRecord, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var rows *sql.Rows
	if game != "" {
		rows, err = db.Query(`SELECT id, base, name, maker, COALESCE(game, 'undertale'), COALESCE(use_vanilla_saves, 0), COALESCE(install_to_app_root, 0), COALESCE(use_butterscotch, 0) FROM mods WHERE game = ? ORDER BY id DESC`, NormalizeGame(game))
	} else {
		rows, err = db.Query(`SELECT id, base, name, maker, COALESCE(game, 'undertale'), COALESCE(use_vanilla_saves, 0), COALESCE(install_to_app_root, 0), COALESCE(use_butterscotch, 0) FROM mods ORDER BY id DESC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []ModRecord
	for rows.Next() {
		var rec ModRecord
		var vanillaSavesInt, rootModeInt, butterscotchInt int
		if err := rows.Scan(&rec.ID, &rec.Base, &rec.Name, &rec.Maker, &rec.Game, &vanillaSavesInt, &rootModeInt, &butterscotchInt); err != nil {
			continue
		}
		rec.Game = NormalizeGame(rec.Game)
		rec.UseVanillaSaves = (vanillaSavesInt != 0)
		rec.InstallToAppRoot = (rootModeInt != 0)
		rec.UseButterscotch = (butterscotchInt != 0)
		records = append(records, rec)
	}
	return records, nil
}

// DeleteBackup removes a backup record by ID from the database.
func DeleteBackup(id int) error {
	db, err := GetDB()
	if err != nil {
		return err
	}
	defer db.Close()

	_, err = db.Exec("DELETE FROM backups WHERE id = ?", id)
	return err
}

// GetModByNameOrId queries the database for a mod by ID if provided, otherwise by name.
func GetModByNameOrId(name string, id string) (*ModRecord, error) {
	db, err := GetDB()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var query string
	var arg interface{}

	if id != "" {
		query = `SELECT id, base, name, maker, COALESCE(game, 'undertale'), COALESCE(use_vanilla_saves, 0), COALESCE(install_to_app_root, 0), COALESCE(use_butterscotch, 0) FROM mods WHERE id = ? LIMIT 1`
		arg = id
	} else if name != "" {
		query = `SELECT id, base, name, maker, COALESCE(game, 'undertale'), COALESCE(use_vanilla_saves, 0), COALESCE(install_to_app_root, 0), COALESCE(use_butterscotch, 0) FROM mods WHERE name = ? ORDER BY id DESC LIMIT 1`
		arg = name
	} else {
		return nil, fmt.Errorf("neither id nor name provided")
	}

	row := db.QueryRow(query, arg)
	var rec ModRecord
	var vanillaSavesInt, rootModeInt, butterscotchInt int
	if err := row.Scan(&rec.ID, &rec.Base, &rec.Name, &rec.Maker, &rec.Game, &vanillaSavesInt, &rootModeInt, &butterscotchInt); err != nil {
		return nil, err
	}
	rec.Game = NormalizeGame(rec.Game)
	rec.UseVanillaSaves = (vanillaSavesInt != 0)
	rec.InstallToAppRoot = (rootModeInt != 0)
	rec.UseButterscotch = (butterscotchInt != 0)
	return &rec, nil
}

// DeleteMod removes a mod record by ID from the database.
func DeleteMod(id int) error {
	db, err := GetDB()
	if err != nil {
		return err
	}
	defer db.Close()

	_, err = db.Exec("DELETE FROM mods WHERE id = ?", id)
	return err
}

// GetVersionNicknames returns a map of clean version -> nickname for the given game.
func GetVersionNicknames(game string) map[string]string {
	out := map[string]string{}
	db, err := GetDB()
	if err != nil {
		return out
	}
	defer db.Close()

	rows, err := db.Query("SELECT version, nickname FROM version_nicknames WHERE game = ?", NormalizeGame(game))
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var ver, nick string
		if err := rows.Scan(&ver, &nick); err == nil && nick != "" {
			out[ver] = nick
		}
	}
	return out
}

// SetVersionNickname sets or clears (when nickname is empty) a nickname for a game version.
func SetVersionNickname(game, version, nickname string) error {
	db, err := GetDB()
	if err != nil {
		return err
	}
	defer db.Close()

	game = NormalizeGame(game)
	version = stripWinSuffix(version)
	nickname = trimSpace(nickname)
	if version == "" {
		return fmt.Errorf("version cannot be empty")
	}
	if nickname == "" {
		_, err = db.Exec("DELETE FROM version_nicknames WHERE game = ? AND version = ?", game, version)
		return err
	}
	_, err = db.Exec(`
		INSERT INTO version_nicknames (game, version, nickname) VALUES (?, ?, ?)
		ON CONFLICT(game, version) DO UPDATE SET nickname = excluded.nickname
	`, game, version, nickname)
	return err
}

func stripWinSuffix(v string) string {
	v = trimSpace(v)
	if len(v) > 2 && v[len(v)-2:] == "-w" {
		return v[:len(v)-2]
	}
	return v
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
