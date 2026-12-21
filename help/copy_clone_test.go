package help

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyDirAndFileCloneIsolation(t *testing.T) {
	old := UseAPFSClone
	UseAPFSClone = true
	t.Cleanup(func() { UseAPFSClone = old })

	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src.app")
	if err := os.MkdirAll(filepath.Join(srcDir, "Contents/Resources"), 0755); err != nil {
		t.Fatal(err)
	}
	asset := filepath.Join(srcDir, "Contents/Resources/asset.dat")
	if err := os.WriteFile(asset, []byte("original-asset"), 0644); err != nil {
		t.Fatal(err)
	}

	dstDir := filepath.Join(tmp, "backup.app")
	if err := CopyDir(srcDir, dstDir, true); err != nil {
		t.Fatalf("CopyDir failed: %v", err)
	}

	// Overwriting inside the clone must never mutate the source.
	clonedAsset := filepath.Join(dstDir, "Contents/Resources/asset.dat")
	if err := os.WriteFile(clonedAsset, []byte("modified-in-backup"), 0644); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(asset); string(got) != "original-asset" {
		t.Fatalf("source mutated through clone: %q", got)
	}

	// Overwriting via CopyFile must also stay isolated from source.
	newData := filepath.Join(tmp, "data.win")
	if err := os.WriteFile(newData, []byte("win-bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := CopyFile(newData, clonedAsset, true); err != nil {
		t.Fatalf("CopyFile failed: %v", err)
	}
	if err := os.WriteFile(clonedAsset, []byte("patched-bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(newData); string(got) != "win-bytes" {
		t.Fatalf("CopyFile source mutated: %q", got)
	}
}

func TestExtractModZipUnwrapsSingleDir(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "mod.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("MyMod/mod.xdelta")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("patch"))
	w2, _ := zw.Create("__MACOSX/._MyMod")
	_, _ = w2.Write([]byte("junk"))
	_ = zw.Close()
	_ = f.Close()

	modDir, cleanupDir, err := ExtractModZip(zipPath, func(string) {})
	if err != nil {
		t.Fatalf("ExtractModZip failed: %v", err)
	}
	defer os.RemoveAll(cleanupDir)

	if filepath.Base(modDir) != "MyMod" {
		t.Fatalf("expected unwrapped dir MyMod, got %s", modDir)
	}
	if _, err := os.Stat(filepath.Join(modDir, "mod.xdelta")); err != nil {
		t.Fatalf("expected mod.xdelta in %s: %v", modDir, err)
	}
}
