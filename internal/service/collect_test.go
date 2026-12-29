package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"netvault/internal/config"
	"netvault/internal/credentials"
	"netvault/internal/domain"
	"netvault/internal/profile"
	"netvault/internal/runner"
	"netvault/internal/store"
	"netvault/internal/testdev"
)

const (
	wholeConfig = "Building configuration...\n\nCurrent configuration : 120 bytes\n!\nhostname sw1\n!\nend\n"
	clockText   = "12:00:00.000 UTC Mon Jan 1 2026\n"
)

func goodOptions() testdev.Options {
	return testdev.Options{Outputs: map[string]string{
		"show running-config": wholeConfig,
		"show clock":          clockText,
	}}
}

func testCollector(t *testing.T, o testdev.Options, password string, status domain.Status) (*Collector, store.Layout) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "data")
	if err := store.Init(root); err != nil {
		t.Fatal(err)
	}
	host, port := testdev.Start(t, o)

	credPath := filepath.Join(t.TempDir(), "credentials.yaml")
	body := fmt.Sprintf("brands:\n  cisco-ios:\n    username: ro\n    password: %s\n    enable_password: enablesecret\n", password)
	if err := os.WriteFile(credPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	creds, err := credentials.Load(credPath)
	if err != nil {
		t.Fatal(err)
	}
	prof, err := profile.LoadProfile("../../profiles/cisco-ios.yaml")
	if err != nil {
		t.Fatal(err)
	}
	env := &Env{
		Config: &config.Config{DataRoot: root},
		Devices: []domain.Device{
			{Name: "sw-test", Address: host, Brand: "cisco-ios", Group: "G1", Status: status},
		},
		Tasks: []domain.Task{{Name: "backup", Commands: []domain.Command{
			{Command: "show running-config", Group: domain.GroupArchive},
			{Command: "show clock", Group: domain.GroupRaw},
		}}},
		Credentials: creds,
		Profiles:    map[string]*profile.Profile{"cisco-ios": prof},
	}
	fixed := time.Date(2026, 1, 4, 2, 30, 0, 0, time.Local)
	c := &Collector{Env: env, Port: port, Now: func() time.Time { return fixed }}
	return c, store.Layout{Root: root}
}

func TestCollectStoresOutputsAndRecordsTheRun(t *testing.T) {
	c, layout := testCollector(t, goodOptions(), "secret", domain.StatusActive)
	out, err := c.Collect("sw-test", "backup")
	if err != nil {
		t.Fatal(err)
	}
	if out.State != store.StateSucceeded || len(out.Files) != 2 {
		t.Fatalf("state = %s, files = %d (%s: %s)", out.State, len(out.Files), out.Class, out.Message)
	}
	archive := store.NewArchive(layout.Root)
	for _, f := range out.Files {
		if err := archive.Verify(f); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(layout.Root, filepath.FromSlash(out.Files[0].Path)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "hostname sw1") || strings.Contains(string(data), "sw1#") {
		t.Fatalf("stored config should hold the config without the prompt: %q", data)
	}

	rec, err := store.LoadRunRecord(layout, ManualSchedule, out.RunID)
	if err != nil {
		t.Fatal(err)
	}
	d := rec.Device("sw-test")
	if d.State != store.StateSucceeded || d.Attempts != 1 || len(d.Files) != 2 {
		t.Fatalf("run record wrong: %+v", d)
	}
}

func TestPartialFailureKeepsGoodFilesAndIsUnfinished(t *testing.T) {
	o := goodOptions()
	o.Outputs["show running-config"] = "Building configuration...\n\nCurrent configuration : 12 bytes\nhostname sw1\n"
	c, layout := testCollector(t, o, "secret", domain.StatusActive)
	out, err := c.Collect("sw-test", "backup")
	if err != nil {
		t.Fatal(err)
	}
	if out.State != store.StateUnfinished || out.Class != string(runner.ClassIncomplete) {
		t.Fatalf("state = %s class = %s", out.State, out.Class)
	}
	if len(out.Files) != 1 || !strings.Contains(out.Files[0].Path, "show-clock") {
		t.Fatalf("only the good output should be stored: %+v", out.Files)
	}
	rec, err := store.LoadRunRecord(layout, ManualSchedule, out.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if d := rec.Device("sw-test"); d.State != store.StateUnfinished || d.Class != "incomplete_output" {
		t.Fatalf("record not updated: %+v", d)
	}
}

func TestLoginFailureStoresNothingButIsRecorded(t *testing.T) {
	c, layout := testCollector(t, goodOptions(), "wrong", domain.StatusActive)
	out, err := c.Collect("sw-test", "backup")
	if err != nil {
		t.Fatal(err)
	}
	if out.State != store.StateUnfinished || out.Class != string(runner.ClassAuth) || len(out.Files) != 0 {
		t.Fatalf("state = %s class = %s files = %d", out.State, out.Class, len(out.Files))
	}
	if _, err := store.LoadRunRecord(layout, ManualSchedule, out.RunID); err != nil {
		t.Fatalf("a failed run must still be recorded: %v", err)
	}
}

func TestRunsThatCannotStartLeaveNoRecord(t *testing.T) {
	c, layout := testCollector(t, goodOptions(), "secret", domain.StatusMaintenance)
	if _, err := c.Collect("sw-test", "backup"); err == nil || !strings.Contains(err.Error(), "maintenance") {
		t.Fatalf("maintenance device was not skipped: %v", err)
	}
	c.Env.Devices[0].Status = domain.StatusActive
	if _, err := c.Collect("nope", "backup"); err == nil {
		t.Error("unknown device accepted")
	}
	if _, err := c.Collect("sw-test", "nope"); err == nil {
		t.Error("unknown task accepted")
	}
	if entries, _ := os.ReadDir(layout.Runs()); len(entries) != 0 {
		t.Fatalf("runs that never started left records: %v", entries)
	}
}

func TestMissingMarkerStopsTheRun(t *testing.T) {
	c, _ := testCollector(t, goodOptions(), "secret", domain.StatusActive)
	c.Env.Config.DataRoot = t.TempDir() // no marker, as with an unmounted volume
	if _, err := c.Collect("sw-test", "backup"); err == nil || !strings.Contains(err.Error(), store.MarkerName) {
		t.Fatalf("got %v, want an error that names the marker", err)
	}
}

func TestSummaryNeverContainsOutput(t *testing.T) {
	o := goodOptions()
	o.Outputs["show running-config"] = "Building configuration...\n\nCurrent configuration : 12 bytes\nhostname sw1\n"
	c, _ := testCollector(t, o, "secret", domain.StatusActive)
	out, err := c.Collect("sw-test", "backup")
	if err != nil {
		t.Fatal(err)
	}
	s := out.Summary()
	if strings.Contains(s, "hostname sw1") || strings.Contains(s, "UTC Mon") {
		t.Fatalf("summary contains output: %s", s)
	}
	if !strings.Contains(s, "show running-config") {
		t.Fatalf("summary should name the failed command: %s", s)
	}
}

func copyTo(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func exampleConfig(t *testing.T) *config.Config {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{
		DataRoot:    filepath.Join(dir, "data"),
		Devices:     filepath.Join(dir, "devices.yaml"),
		Tasks:       filepath.Join(dir, "tasks.yaml"),
		Credentials: filepath.Join(dir, "credentials.yaml"),
		Profiles:    "../../profiles",
	}
	copyTo(t, "../../examples/devices.example.yaml", cfg.Devices)
	copyTo(t, "../../examples/tasks.example.yaml", cfg.Tasks)
	copyTo(t, "../../examples/credentials.example.yaml", cfg.Credentials)
	return cfg
}

func TestLoadEnvFromExamples(t *testing.T) {
	env, err := LoadEnv(exampleConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(env.Devices) == 0 || len(env.Tasks) == 0 || env.Profiles["cisco-ios"] == nil {
		t.Fatal("environment not fully loaded")
	}
}

func TestLoadEnvRejectsBrandProblemsNamingTheDevice(t *testing.T) {
	cfg := exampleConfig(t)
	devices := "devices:\n  - name: sw-01\n    address: 192.0.2.10\n    brand: other\n    group: G1\n"
	if err := os.WriteFile(cfg.Devices, []byte(devices), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEnv(cfg); err == nil || !strings.Contains(err.Error(), "sw-01") {
		t.Fatalf("unknown brand not reported with the device: %v", err)
	}

	cfg = exampleConfig(t)
	creds := "brands:\n  x:\n    username: a\n    password: b\n"
	if err := os.WriteFile(cfg.Credentials, []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEnv(cfg); err == nil || !strings.Contains(err.Error(), "cisco-ios") {
		t.Fatalf("missing credential not reported: %v", err)
	}
}