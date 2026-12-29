package store

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var testTime = time.Date(2026, 1, 4, 2, 30, 0, 0, time.Local)

func newArchive(t *testing.T) *Archive {
	t.Helper()
	root := filepath.Join(t.TempDir(), "data")
	if err := Init(root); err != nil {
		t.Fatal(err)
	}
	return NewArchive(root)
}

func TestWriteUsesLayoutAndName(t *testing.T) {
	a := newArchive(t)
	data := []byte("hostname sw1\nend\n")
	rec, err := a.Write("backup", "sw-1", "show running-config", "archive", testTime, data)
	if err != nil {
		t.Fatal(err)
	}
	want := "archive/backup/sw-1/2026/01/04/sw-1__show-running-config__20260104-023000.txt"
	if rec.Path != want {
		t.Fatalf("path = %s, want %s", rec.Path, want)
	}
	sum := sha256.Sum256(data)
	if rec.Size != int64(len(data)) || rec.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("size or checksum wrong: %+v", rec)
	}
	got, err := os.ReadFile(filepath.Join(a.Layout.Root, filepath.FromSlash(rec.Path)))
	if err != nil || string(got) != string(data) {
		t.Fatalf("stored content wrong: %v", err)
	}
	if err := a.Verify(rec); err != nil {
		t.Fatal(err)
	}
}

func TestNeverOverwrites(t *testing.T) {
	a := newArchive(t)
	first, err := a.Write("backup", "sw-1", "show clock", "raw", testTime, []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.Write("backup", "sw-1", "show clock", "raw", testTime, []byte("two"))
	if err != nil {
		t.Fatal(err)
	}
	if first.Path == second.Path || !strings.HasSuffix(second.Path, "-2.txt") {
		t.Fatalf("collision not handled: %s and %s", first.Path, second.Path)
	}
	got, _ := os.ReadFile(filepath.Join(a.Layout.Root, filepath.FromSlash(first.Path)))
	if string(got) != "one" {
		t.Fatal("the first file was changed")
	}
}

func TestNoTempFilesLeftBehind(t *testing.T) {
	a := newArchive(t)
	for i := 0; i < 2; i++ {
		if _, err := a.Write("backup", "sw-1", "show clock", "raw", testTime, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(a.Layout.Tmp())
	if err != nil || len(entries) != 0 {
		t.Fatalf("temp folder not empty: %v %v", entries, err)
	}
}

func TestUnsafeNamesRejected(t *testing.T) {
	a := newArchive(t)
	for _, bad := range []string{"", ".", "..", "../x", "a/b", `a\b`, "a:b"} {
		if _, err := a.Write(bad, "sw-1", "show clock", "raw", testTime, []byte("x")); err == nil {
			t.Errorf("task %q accepted", bad)
		}
		if _, err := a.Write("backup", bad, "show clock", "raw", testTime, []byte("x")); err == nil {
			t.Errorf("device %q accepted", bad)
		}
	}
	entries, err := os.ReadDir(a.Layout.Archive())
	if err != nil || len(entries) != 0 {
		t.Fatalf("a rejected write created folders: %v %v", entries, err)
	}
}

func TestVerifyDetectsProblems(t *testing.T) {
	a := newArchive(t)
	rec, err := a.Write("backup", "sw-1", "show clock", "raw", testTime, []byte("original"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.Layout.Root, filepath.FromSlash(rec.Path))

	outside := rec
	outside.Path = "../outside.txt"
	if err := a.Verify(outside); err == nil {
		t.Error("a path outside the data root was accepted")
	}
	if err := os.WriteFile(path, []byte("changed!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(rec); err == nil {
		t.Error("a changed file passed verification")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(rec); err == nil {
		t.Error("a missing file passed verification")
	}
}

func TestCommandSlug(t *testing.T) {
	cases := map[string]string{
		"show running-config":          "show-running-config",
		"Show Version":                 "show-version",
		"show ip route | include 10.0": "show-ip-route-include-10-0",
		"!!!":                          "command",
		strings.Repeat("a", 100):       strings.Repeat("a", 60),
	}
	for in, want := range cases {
		if got := CommandSlug(in); got != want {
			t.Errorf("CommandSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilesAreOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not checked on Windows")
	}
	a := newArchive(t)
	rec, err := a.Write("backup", "sw-1", "show clock", "raw", testTime, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(a.Layout.Root, filepath.FromSlash(rec.Path)))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("file is readable by group or others: %o", info.Mode().Perm())
	}
}