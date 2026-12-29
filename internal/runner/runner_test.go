package runner

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"netvault/internal/credentials"
	"netvault/internal/domain"
	"netvault/internal/profile"
	"netvault/internal/testdev"
)

const (
	wholeConfig = "Building configuration...\n\nCurrent configuration : 120 bytes\n!\nhostname sw1\n!\nend\n"
	clockText   = "12:00:00.000 UTC Mon Jan 1 2026\n"
)

func loadProfile(t *testing.T) *profile.Profile {
	t.Helper()
	p, err := profile.LoadProfile("../../profiles/cisco-ios.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func credStore(t *testing.T, password, enable string) *credentials.Store {
	t.Helper()
	body := fmt.Sprintf("brands:\n  cisco-ios:\n    username: ro\n    password: %s\n    enable_password: %s\n", password, enable)
	path := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := credentials.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func goodOptions() testdev.Options {
	return testdev.Options{Outputs: map[string]string{
		"show running-config": wholeConfig,
		"show clock":          clockText,
	}}
}

func backupTask() domain.Task {
	return domain.Task{Name: "backup", Commands: []domain.Command{
		{Command: "show running-config", Group: domain.GroupArchive},
		{Command: "show clock", Group: domain.GroupRaw},
	}}
}

type env struct {
	r   *Runner
	dev domain.Device
}

func newEnv(t *testing.T, o testdev.Options, password, enable string) env {
	t.Helper()
	host, port := testdev.Start(t, o)
	return env{
		r: &Runner{
			Profiles:    map[string]*profile.Profile{"cisco-ios": loadProfile(t)},
			Credentials: credStore(t, password, enable),
			PinDir:      t.TempDir(),
			Port:        port,
		},
		dev: domain.Device{Name: "sw-test", Address: host, Brand: "cisco-ios", Group: "G1", Status: domain.StatusActive},
	}
}

func TestRunSuccess(t *testing.T) {
	e := newEnv(t, goodOptions(), "secret", "enablesecret")
	res := e.r.Run(e.dev, backupTask())
	if !res.OK() {
		t.Fatalf("run failed: %s: %s", res.Class, res.Message)
	}
	cfg := res.Commands[0]
	if !cfg.Ran || !strings.Contains(cfg.Output, "hostname sw1") {
		t.Fatal("running config not collected")
	}
	if strings.HasPrefix(cfg.Output, "show running-config") || strings.Contains(cfg.Output, "sw1#") {
		t.Fatalf("echoed command or prompt left in output: %q", cfg.Output)
	}
	if !strings.Contains(res.Commands[1].Output, "UTC") {
		t.Fatal("second command not collected")
	}
}

func TestWrongPasswordIsAuthFailureAndNotRetried(t *testing.T) {
	e := newEnv(t, goodOptions(), "wrong", "enablesecret")
	res := e.r.Run(e.dev, backupTask())
	if res.Class != ClassAuth {
		t.Fatalf("class = %q (%s), want %q", res.Class, res.Message, ClassAuth)
	}
	if res.Retryable() {
		t.Fatal("authentication failure must not be retried")
	}
	for _, c := range res.Commands {
		if c.Ran {
			t.Fatal("a command ran after the login failed")
		}
	}
}

func TestWrongEnableSecretIsNotRetried(t *testing.T) {
	e := newEnv(t, goodOptions(), "secret", "wrong")
	res := e.r.Run(e.dev, backupTask())
	if res.Class != ClassEnable || res.Retryable() {
		t.Fatalf("class = %q retryable = %v, want %q and false", res.Class, res.Retryable(), ClassEnable)
	}
}

func TestTruncatedConfigIsRetryableAndNotKept(t *testing.T) {
	o := goodOptions()
	o.Outputs["show running-config"] = "Building configuration...\n\nCurrent configuration : 12 bytes\nhostname sw1\n"
	e := newEnv(t, o, "secret", "enablesecret")
	res := e.r.Run(e.dev, backupTask())
	if res.Class != ClassIncomplete || !res.Retryable() {
		t.Fatalf("class = %q retryable = %v, want incomplete and true", res.Class, res.Retryable())
	}
	if res.Commands[0].Output != "" {
		t.Fatal("incomplete output was kept")
	}
	if !res.Commands[1].Ran || res.Commands[1].Class != ClassNone {
		t.Fatal("the next command should still run and pass")
	}
}

func TestUnknownCommandIsDeviceErrorAndNotRetried(t *testing.T) {
	e := newEnv(t, goodOptions(), "secret", "enablesecret")
	task := domain.Task{Name: "t", Commands: []domain.Command{
		{Command: "show bogus", Group: domain.GroupRaw},
		{Command: "show clock", Group: domain.GroupRaw},
	}}
	res := e.r.Run(e.dev, task)
	if res.Class != ClassDevice || res.Retryable() {
		t.Fatalf("class = %q retryable = %v, want device_error and false", res.Class, res.Retryable())
	}
	if !res.Commands[1].Ran || res.Commands[1].Output == "" {
		t.Fatal("the command after the error should still run")
	}
}

func TestUnreachableDeviceIsRetryable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // nothing listens on this port any more

	r := &Runner{
		Profiles:    map[string]*profile.Profile{"cisco-ios": loadProfile(t)},
		Credentials: credStore(t, "secret", "enablesecret"),
		PinDir:      t.TempDir(),
		Port:        port,
	}
	dev := domain.Device{Name: "sw-test", Address: "127.0.0.1", Brand: "cisco-ios", Group: "G1"}
	res := r.Run(dev, backupTask())
	if res.Class != ClassUnreachable || !res.Retryable() {
		t.Fatalf("class = %q (%s), want unreachable and retryable", res.Class, res.Message)
	}
}

func TestChangedHostKeyStopsTheRun(t *testing.T) {
	e := newEnv(t, goodOptions(), "secret", "enablesecret")
	pin := filepath.Join(e.r.PinDir, "sw-test.pin")
	if err := os.WriteFile(pin, []byte("SHA256:notthekey\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := e.r.Run(e.dev, backupTask())
	if res.Class != ClassHostKey || res.Retryable() {
		t.Fatalf("class = %q (%s), want host_key_changed and not retryable", res.Class, res.Message)
	}
}

func TestMissingProfileAndCredentialAreConfigErrors(t *testing.T) {
	e := newEnv(t, goodOptions(), "secret", "enablesecret")

	e.r.Profiles = map[string]*profile.Profile{}
	if res := e.r.Run(e.dev, backupTask()); res.Class != ClassConfig || res.Retryable() {
		t.Fatalf("missing profile: class = %q, want config_error and not retryable", res.Class)
	}

	e.r.Profiles = map[string]*profile.Profile{"other": loadProfile(t)}
	e.dev.Brand = "other"
	if res := e.r.Run(e.dev, backupTask()); res.Class != ClassConfig {
		t.Fatalf("missing credential: class = %q, want config_error", res.Class)
	}
}

func TestPrintingAResultNeverShowsOutput(t *testing.T) {
	e := newEnv(t, goodOptions(), "secret", "enablesecret")
	res := e.r.Run(e.dev, backupTask())
	if !res.OK() {
		t.Fatalf("run failed: %s", res.Message)
	}
	out := fmt.Sprintf("%v %+v %#v %v %#v", res, res, res, res.Commands, res.Commands)
	if strings.Contains(out, "hostname sw1") || strings.Contains(out, "UTC Mon") {
		t.Fatalf("printed result contains output: %s", out)
	}
}