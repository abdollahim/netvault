package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitCreatesLayoutAndMarker(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	if err := Init(root); err != nil {
		t.Fatal(err)
	}
	if err := Check(root); err != nil {
		t.Fatal(err)
	}
	for _, d := range (Layout{Root: root}).dirs() {
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			t.Errorf("folder not created: %s", d)
		}
	}
}

func TestInitIsRepeatableAndKeepsData(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	if err := Init(root); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(root, "archive", "keep.txt")
	if err := os.WriteFile(kept, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Init(root); err != nil {
		t.Fatalf("second init failed: %v", err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("second init removed data")
	}
}

func TestInitRefusesFolderWithOtherFiles(t *testing.T) {
	root := t.TempDir()
	other := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Init(root)
	if err == nil || !strings.Contains(err.Error(), MarkerName) {
		t.Fatalf("got %v, want a refusal that names the marker", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("the existing file was touched")
	}
}

func TestInitAcceptsFreshVolumeWithLostAndFound(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "lost+found"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Init(root); err != nil {
		t.Fatalf("fresh volume refused: %v", err)
	}
}

func TestInitRejectsAFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Init(f); err == nil {
		t.Fatal("a file was accepted as data_root")
	}
}

func TestCheckDetectsMissingMarker(t *testing.T) {
	err := Check(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), MarkerName) {
		t.Fatalf("got %v, want an error that names the marker", err)
	}
}

func TestCheckDetectsMissingFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	if err := Init(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "pins")); err != nil {
		t.Fatal(err)
	}
	if err := Check(root); err == nil || !strings.Contains(err.Error(), "pins") {
		t.Fatalf("got %v, want an error that names the folder", err)
	}
}