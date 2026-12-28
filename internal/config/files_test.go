package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDevicesExampleLoads(t *testing.T) {
	devs, err := LoadDevices("../../examples/devices.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) == 0 {
		t.Fatal("example has no devices")
	}
}

func TestTasksExampleLoads(t *testing.T) {
	tasks, err := LoadTasks("../../examples/tasks.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) == 0 {
		t.Fatal("example has no tasks")
	}
}

func TestDevicesUnknownFieldRejected(t *testing.T) {
	p := write(t, "devices:\n  - name: sw-01\n    address: 192.0.2.10\n    brand: b\n    group: G1\n    colour: red\n")
	_, err := LoadDevices(p)
	if err == nil || !strings.Contains(err.Error(), "colour") {
		t.Fatalf("unknown field not reported: %v", err)
	}
}

func TestInvalidDeviceNamesTheDevice(t *testing.T) {
	p := write(t, "devices:\n  - name: sw-01\n    address: 192.0.2.10\n    brand: b\n    group: G1\n    status: broken\n")
	_, err := LoadDevices(p)
	if err == nil || !strings.Contains(err.Error(), "sw-01") {
		t.Fatalf("error does not name the device: %v", err)
	}
}

func TestTaskWithNewlineRejected(t *testing.T) {
	p := write(t, "tasks:\n  - name: t\n    commands:\n      - command: \"show version\\nreload\"\n        group: raw\n")
	if _, err := LoadTasks(p); err == nil {
		t.Fatal("command with a newline accepted")
	}
}