package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitCreatesMarkerAndUnknownCommandFails(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "paths:\n  data_root: ../data\n  log_dir: ../logs\nfiles:\n  devices: devices.yaml\n  tasks: tasks.yaml\n  credentials: credentials.yaml\n  profiles: ../profiles\n"
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	if code := run([]string{"--config", cfg, "init"}); code != 0 {
		t.Fatalf("init returned %d", code)
	}
	if _, err := os.Stat(filepath.Join(root, "data", ".netvault-data")); err != nil {
		t.Fatal("marker not created")
	}
	if code := run([]string{"bogus"}); code != 2 {
		t.Fatalf("unknown command returned %d, want 2", code)
	}
	if code := run([]string{"version"}); code != 0 {
		t.Fatalf("version returned %d", code)
	}
}

func TestCollectNeedsDeviceAndTask(t *testing.T) {
	if code := run([]string{"collect"}); code != 2 {
		t.Fatalf("collect without options returned %d, want 2", code)
	}
	if code := run([]string{"collect", "--device", "x"}); code != 2 {
		t.Fatalf("collect without a task returned %d, want 2", code)
	}
}