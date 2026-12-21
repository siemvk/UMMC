package help

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDownloadWindowsPatchAction(t *testing.T) {
	xdeltaBin, err := findXdelta()
	if err != nil {
		t.Skipf("xdelta3 not available: %v", err)
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	src := filepath.Join(tmp, "game.ios")
	want := []byte("windows data.win content 1234567890")
	srcData := []byte("macos game.ios content 1234567890")
	if err := os.WriteFile(src, srcData, 0644); err != nil {
		t.Fatal(err)
	}

	winFile := filepath.Join(tmp, "win.bin")
	if err := os.WriteFile(winFile, want, 0644); err != nil {
		t.Fatal(err)
	}

	patchFile := filepath.Join(tmp, "main.xdelta")
	if out, err := exec.Command(xdeltaBin, "-e", "-s", src, winFile, patchFile).CombinedOutput(); err != nil {
		t.Fatalf("xdelta3 encode failed: %v (%s)", err, out)
	}
	patchBytes, err := os.ReadFile(patchFile)
	if err != nil {
		t.Fatal(err)
	}

	badPatchFile := filepath.Join(tmp, "bad.xdelta")
	if err := os.WriteFile(badPatchFile, []byte("not a valid xdelta patch"), 0644); err != nil {
		t.Fatal(err)
	}
	badPatchBytes, _ := os.ReadFile(badPatchFile)

	manifest := map[string]patchGameEntry{
		UndertaleAppID: {
			Name: "Undertale",
			Builds: []patchBuildEntry{
				{
					BuildID: "9999999",
					Patches: map[string]patchManifestEntry{
						"main": {Key: "patches/391540/9999999/main.xdelta", Size: int64(len(badPatchBytes))},
					},
				},
				{
					BuildID: "4279148",
					Patches: map[string]patchManifestEntry{
						"main": {Key: "patches/391540/4279148/main.xdelta", Size: int64(len(patchBytes))},
					},
				},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/patches/info.json":
			_ = json.NewEncoder(w).Encode(manifest)
		case "/patches/patches/391540/9999999/main.xdelta":
			_, _ = w.Write(badPatchBytes)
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

	dst, err := DownloadWindowsPatchAction(src, "", func(string) {})
	if err != nil {
		t.Fatalf("DownloadWindowsPatchAction failed: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("failed to read output %s: %v", dst, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("unexpected data.win contents: got %q, want %q", got, want)
	}
}

func TestDownloadDeltarunePatchesAction(t *testing.T) {
	xdeltaBin, err := findXdelta()
	if err != nil {
		t.Skipf("xdelta3 not available: %v", err)
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)

	appPath := filepath.Join(tmp, "DELTARUNE.app")
	resDir := filepath.Join(appPath, "Contents/Resources")
	makePatch := func(relMac string, macData, winData []byte) []byte {
		t.Helper()
		macPath := filepath.Join(resDir, relMac)
		if err := os.MkdirAll(filepath.Dir(macPath), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(macPath, macData, 0644); err != nil {
			t.Fatal(err)
		}
		winPath := filepath.Join(tmp, "win-"+filepath.Base(filepath.Dir(macPath)))
		if err := os.WriteFile(winPath, winData, 0644); err != nil {
			t.Fatal(err)
		}
		pPath := winPath + ".xdelta"
		if out, err := exec.Command(xdeltaBin, "-e", "-s", macPath, winPath, pPath).CombinedOutput(); err != nil {
			t.Fatalf("xdelta3 encode failed: %v (%s)", err, out)
		}
		b, err := os.ReadFile(pPath)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	wantLauncher := []byte("deltarune windows launcher")
	wantCh1 := []byte("deltarune windows chapter 1")
	pLauncher := makePatch("game.ios", []byte("deltarune mac launcher"), wantLauncher)
	pCh1 := makePatch("chapter1_mac/game.ios", []byte("deltarune mac chapter 1"), wantCh1)

	files := map[string][]byte{
		"/patches/patches/1671210/24484059/launcher.xdelta": pLauncher,
		"/patches/patches/1671210/24484059/chapter1.xdelta": pCh1,
		"/patches/patches/1671210/24484059/chapter2.xdelta": []byte("unused"),
	}
	manifest := map[string]patchGameEntry{
		DeltaruneAppID: {
			Name: "Deltarune",
			Builds: []patchBuildEntry{
				{
					BuildID: "24484059",
					Patches: map[string]patchManifestEntry{
						"launcher": {Key: "patches/1671210/24484059/launcher.xdelta", Size: int64(len(pLauncher))},
						"chapter1": {Key: "patches/1671210/24484059/chapter1.xdelta", Size: int64(len(pCh1))},
						"chapter2": {Key: "patches/1671210/24484059/chapter2.xdelta", Size: 6},
					},
				},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/patches/info.json" {
			_ = json.NewEncoder(w).Encode(manifest)
			return
		}
		if b, ok := files[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	oldURL := PatchesBaseURL
	PatchesBaseURL = srv.URL + "/patches"
	t.Cleanup(func() { PatchesBaseURL = oldURL })

	outDir, err := DownloadDeltarunePatchesAction(appPath, "", func(string) {})
	if err != nil {
		t.Fatalf("DownloadDeltarunePatchesAction failed: %v", err)
	}

	for rel, want := range map[string][]byte{
		"data.win":                  wantLauncher,
		"chapter1_windows/data.win": wantCh1,
	} {
		got, err := os.ReadFile(filepath.Join(outDir, rel))
		if err != nil {
			t.Fatalf("missing output %s: %v", rel, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s mismatch: got %q, want %q", rel, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "chapter2_windows/data.win")); !os.IsNotExist(err) {
		t.Fatalf("expected missing local chapter2 to be skipped, stat err=%v", err)
	}
}
