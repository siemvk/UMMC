package help

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGameIsolationAndLegacyMigration(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	// Create a legacy saves table without the game column and verify migration preserves rows.
	db, err := GetDB()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE saves (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			mod_name TEXT NOT NULL,
			path TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(name, mod_name)
		);
		INSERT INTO saves (name, mod_name, path) VALUES ('Save 1', 'Vanilla', '/tmp/ut-save');
	`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	// Create same save name + mod name in both games; must not collide.
	if _, err := CreateEmptySaveForGame(GameDeltarune, "Save 1", "Vanilla", func(string) {}); err != nil {
		t.Fatalf("CreateEmptySaveForGame(deltarune) failed: %v", err)
	}

	utSaves, err := GetSavesForGame(GameUndertale, "")
	if err != nil {
		t.Fatal(err)
	}
	drSaves, err := GetSavesForGame(GameDeltarune, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(utSaves) != 1 || utSaves[0].Game != GameUndertale || utSaves[0].Name != "Save 1" {
		t.Fatalf("unexpected Undertale saves after migration: %+v", utSaves)
	}
	if len(drSaves) != 1 || drSaves[0].Game != GameDeltarune || drSaves[0].Name != "Save 1" {
		t.Fatalf("unexpected Deltarune saves: %+v", drSaves)
	}

	// Mods are scoped per game.
	if _, err := AddModForGame(GameUndertale, "1.08", "SharedName", "A", false, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := AddModForGame(GameDeltarune, "vanilla", "SharedName", "B", false, false, false); err != nil {
		t.Fatal(err)
	}
	utMods, _ := GetModsForGame(GameUndertale)
	drMods, _ := GetModsForGame(GameDeltarune)
	if len(utMods) != 1 || utMods[0].Maker != "A" {
		t.Fatalf("unexpected UT mods: %+v", utMods)
	}
	if len(drMods) != 1 || drMods[0].Maker != "B" {
		t.Fatalf("unexpected DR mods: %+v", drMods)
	}

	// Deltarune chapter patch targeting.
	app := filepath.Join(tmp, "DELTARUNE.app")
	if got := resolvePatchTarget(GameDeltarune, app, "chapter2_win.xdelta"); got != filepath.Join(app, "Contents/Resources/chapter2_mac/game.ios") {
		t.Fatalf("unexpected chapter2 patch target: %s", got)
	}
	if got := resolvePatchTarget(GameDeltarune, app, "launcher.xdelta"); got != filepath.Join(app, "Contents/Resources/game.ios") {
		t.Fatalf("unexpected launcher patch target: %s", got)
	}

	// InjectWindowsDataForGame maps Deltarune chapters.
	winDir := filepath.Join(tmp, "UMMC/windows/deltarune")
	_ = os.MkdirAll(filepath.Join(winDir, "chapter1_windows"), 0755)
	_ = os.WriteFile(filepath.Join(winDir, "data.win"), []byte("win-launcher"), 0644)
	_ = os.WriteFile(filepath.Join(winDir, "chapter1_windows/data.win"), []byte("win-ch1"), 0644)
	_ = os.MkdirAll(filepath.Join(app, "Contents/Resources/chapter1_mac"), 0755)

	if err := InjectWindowsDataForGame(GameDeltarune, winDir, app, func(string) {}); err != nil {
		t.Fatalf("InjectWindowsDataForGame(deltarune) failed: %v", err)
	}
	if !IsWinPatched(app) {
		t.Fatalf("expected IsWinPatched(DELTARUNE.app) to be true after inject")
	}
	if b, err := os.ReadFile(filepath.Join(app, "Contents/Resources/chapter1_mac/game.ios")); err != nil || string(b) != "win-ch1" {
		t.Fatalf("unexpected chapter1 injected content: %q err=%v", b, err)
	}
}

func TestEnsureWindowsBase(t *testing.T) {
	xdeltaBin, err := findXdelta()
	if err != nil {
		t.Skipf("xdelta3 not available: %v", err)
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	appDir := filepath.Join(tmp, "Library/Application Support/Steam/steamapps/common/Undertale/UNDERTALE.app/Contents/Resources")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}
	macData := []byte("undertale macos original bytes 1234")
	winData := []byte("undertale windows patched bytes 5678")
	gameIos := filepath.Join(appDir, "game.ios")
	if err := os.WriteFile(gameIos, macData, 0644); err != nil {
		t.Fatal(err)
	}
	winTmp := filepath.Join(tmp, "win.bin")
	if err := os.WriteFile(winTmp, winData, 0644); err != nil {
		t.Fatal(err)
	}
	patchPath := filepath.Join(tmp, "main.xdelta")
	if out, err := exec.Command(xdeltaBin, "-e", "-s", gameIos, winTmp, patchPath).CombinedOutput(); err != nil {
		t.Fatalf("xdelta3 encode failed: %v (%s)", err, out)
	}
	patchBytes, _ := os.ReadFile(patchPath)

	manifest := map[string]patchGameEntry{
		UndertaleAppID: {
			Name: "Undertale",
			Builds: []patchBuildEntry{{
				BuildID: "4279148",
				Patches: map[string]patchManifestEntry{
					"main": {Key: "patches/391540/4279148/main.xdelta", Size: int64(len(patchBytes))},
				},
			}},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/patches/info.json":
			_ = json.NewEncoder(w).Encode(manifest)
		case "/patches/patches/391540/4279148/main.xdelta":
			_, _ = w.Write(patchBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldURL := PatchesBaseURL
	PatchesBaseURL = srv.URL + "/patches"
	t.Cleanup(func() { PatchesBaseURL = oldURL })

	if err := EnsureWindowsBase(GameUndertale, func(string) {}); err != nil {
		t.Fatalf("EnsureWindowsBase failed: %v", err)
	}

	appPath := filepath.Dir(filepath.Dir(appDir))
	if !IsWinPatched(appPath) {
		t.Fatalf("expected winpatchdetect marker after EnsureWindowsBase")
	}
	if got, _ := os.ReadFile(gameIos); string(got) != string(winData) {
		t.Fatalf("expected injected Windows bytes, got %q", got)
	}
	backups, err := GetBackupsForGame(GameUndertale)
	if err != nil || len(backups) != 2 {
		t.Fatalf("expected both clean and -w backups, got %+v (err=%v)", backups, err)
	}
}

func TestSteamBuildIDParsingAndPriority(t *testing.T) {
	acf := `"AppState"
{
	"appid"		"391540"
	"TargetBuildID"		"9999999"
	"buildid"		"4279148"
}
`
	if got := parseSteamBuildID([]byte(acf)); got != "4279148" {
		t.Fatalf("expected buildid 4279148, got %q", got)
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	steamApps := filepath.Join(tmp, "Library/Application Support/Steam/steamapps")
	if err := os.MkdirAll(steamApps, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(steamApps, "appmanifest_391540.acf"), []byte(acf), 0644); err != nil {
		t.Fatal(err)
	}
	if got := GameDefaultVersion(GameUndertale); got != "4279148" {
		t.Fatalf("expected GameDefaultVersion=4279148, got %q", got)
	}

	builds := []patchBuildEntry{
		{BuildID: "5555555", Patches: map[string]patchManifestEntry{"main": {Key: "a"}}},
		{BuildID: "4279148", Patches: map[string]patchManifestEntry{"main": {Key: "b"}}},
	}
	ordered := prioritizeBuildID(builds, "4279148", "", true)
	if len(ordered) != 2 || ordered[0].BuildID != "4279148" {
		t.Fatalf("expected installed build 4279148 first, got %+v", ordered)
	}
}

func TestVersionNicknamesAndListPatchBuilds(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	if err := SetVersionNickname(GameUndertale, "4279148-w", "1.08"); err != nil {
		t.Fatal(err)
	}
	nicks := GetVersionNicknames(GameUndertale)
	if got := FormatVersionLabel("4279148-w", true, nicks); got != "4279148 (1.08, latest)" {
		t.Fatalf("unexpected label: %q", got)
	}
	if err := SetVersionNickname(GameUndertale, "4279148", ""); err != nil {
		t.Fatal(err)
	}
	if got := FormatVersionLabel("4279148", true, GetVersionNicknames(GameUndertale)); got != "4279148 (latest)" {
		t.Fatalf("expected cleared nickname label, got %q", got)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]patchGameEntry{
			UndertaleAppID: {
				Name: "Undertale",
				Builds: []patchBuildEntry{
					{BuildID: "4279148", UpdatedAt: "2026-12-20T00:00:00Z", Patches: map[string]patchManifestEntry{"main": {Key: "a"}}},
					{BuildID: "1234567", UpdatedAt: "2025-01-01T00:00:00Z", Patches: map[string]patchManifestEntry{"main": {Key: "b"}}},
				},
			},
		})
	}))
	defer srv.Close()

	oldURL := PatchesBaseURL
	PatchesBaseURL = srv.URL
	t.Cleanup(func() { PatchesBaseURL = oldURL })

	builds, err := ListAvailablePatchBuilds(GameUndertale)
	if err != nil || len(builds) != 2 || !builds[0].IsLatest || builds[1].IsLatest {
		t.Fatalf("unexpected patch builds: %+v (err=%v)", builds, err)
	}
}
