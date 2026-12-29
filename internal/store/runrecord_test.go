package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newLayout(t *testing.T) Layout {
	t.Helper()
	root := filepath.Join(t.TempDir(), "data")
	if err := Init(root); err != nil {
		t.Fatal(err)
	}
	return Layout{Root: root}
}

func TestRunRecordSaveAndLoad(t *testing.T) {
	l := newLayout(t)
	started := time.Date(2026, 1, 4, 2, 30, 0, 0, time.Local)
	rr := NewRunRecord("cisco-weekly", "backup", started, []string{"sw-1", "sw-2"})
	if rr.ID != "20260104-023000" {
		t.Fatalf("run id = %s", rr.ID)
	}
	d := rr.Device("sw-1")
	d.State = StateSucceeded
	d.Attempts = 1
	d.Files = []FileRecord{{Command: "show clock", Group: "raw", Path: "archive/x", Size: 3, SHA256: "abc"}}
	if err := rr.Save(l); err != nil {
		t.Fatal(err)
	}

	got, err := LoadRunRecord(l, "cisco-weekly", rr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Task != "backup" || len(got.Devices) != 2 || !got.Started.Equal(started) {
		t.Fatalf("record not restored: %+v", got)
	}
	if got.Device("sw-2").State != StatePending {
		t.Fatal("untouched device should still be pending")
	}
	files := got.Device("sw-1").Files
	if len(files) != 1 || files[0].Path != "archive/x" {
		t.Fatalf("files not restored: %+v", files)
	}
	if got.Device("missing") != nil {
		t.Fatal("unknown device should return nil")
	}
}

func TestSaveReplacesAtomicallyAndLeavesNoTemp(t *testing.T) {
	l := newLayout(t)
	rr := NewRunRecord("s", "t", time.Now(), []string{"sw-1"})
	rr.Device("sw-1").State = StateInProgress
	if err := rr.Save(l); err != nil {
		t.Fatal(err)
	}
	rr.Device("sw-1").State = StateSucceeded
	if err := rr.Save(l); err != nil {
		t.Fatal(err)
	}
	got, err := LoadRunRecord(l, "s", rr.ID)
	if err != nil || got.Device("sw-1").State != StateSucceeded {
		t.Fatalf("latest state not saved: %v", err)
	}
	if entries, _ := os.ReadDir(l.Tmp()); len(entries) != 0 {
		t.Fatalf("temp folder not empty: %v", entries)
	}
}

func TestRunRecordRejectsUnsafeNames(t *testing.T) {
	l := newLayout(t)
	rr := NewRunRecord("../x", "t", time.Now(), nil)
	if err := rr.Save(l); err == nil {
		t.Error("unsafe schedule name accepted by Save")
	}
	if _, err := LoadRunRecord(l, "..", "id"); err == nil {
		t.Error("unsafe schedule name accepted by Load")
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	l := newLayout(t)
	dir := filepath.Join(l.Runs(), "s")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"r1","schedule":"s","task":"t","started":"2026-01-04T02:30:00Z","devices":[],"colour":"red"}`
	if err := os.WriteFile(filepath.Join(dir, "r1.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRunRecord(l, "s", "r1"); err == nil || !strings.Contains(err.Error(), "colour") {
		t.Fatalf("unknown field not reported: %v", err)
	}
}

func TestLoadMissingRecord(t *testing.T) {
	l := newLayout(t)
	if _, err := LoadRunRecord(l, "s", "nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want a not-exist error", err)
	}
}