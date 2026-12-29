package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const relativeBody = `paths:
  data_root: ../data
  log_dir: ../logs
files:
  devices: devices.yaml
  tasks: tasks.yaml
  credentials: credentials.yaml
  profiles: ../profiles
`

func writeConfig(t *testing.T, dir, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExampleLoads(t *testing.T) {
	c, err := Load("../../examples/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.DataRoot == "" || c.LogDir == "" {
		t.Fatal("example paths not loaded")
	}
}

func TestRelativePathsResolveAgainstConfigFolder(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "config")
	c, err := Load(writeConfig(t, dir, relativeBody))
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		c.DataRoot:    filepath.Join(root, "data"),
		c.LogDir:      filepath.Join(root, "logs"),
		c.Devices:     filepath.Join(dir, "devices.yaml"),
		c.Credentials: filepath.Join(dir, "credentials.yaml"),
		c.Profiles:    filepath.Join(root, "profiles"),
	}
	for got, want := range checks {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestAbsolutePathsAreKept(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "data")
	body := "paths:\n  data_root: '" + data + "'\n  log_dir: '" + filepath.Join(base, "logs") + "'\n" +
		"files:\n  devices: '" + filepath.Join(base, "d.yaml") + "'\n  tasks: '" + filepath.Join(base, "t.yaml") +
		"'\n  credentials: '" + filepath.Join(base, "c.yaml") + "'\n  profiles: '" + filepath.Join(base, "p") + "'\n"
	c, err := Load(writeConfig(t, filepath.Join(base, "elsewhere"), body))
	if err != nil {
		t.Fatal(err)
	}
	if c.DataRoot != data {
		t.Fatalf("got %s, want %s", c.DataRoot, data)
	}
}

func TestLoggingDefaults(t *testing.T) {
	c, err := Load(writeConfig(t, t.TempDir(), relativeBody))
	if err != nil {
		t.Fatal(err)
	}
	l := c.Logging
	if l.Level != "info" || l.MaxSizeMB != 100 || l.MaxAgeDays != 180 || l.MaxFiles != 50 || !l.Compress {
		t.Fatalf("unexpected defaults: %+v", l)
	}
}

func TestLoggingOverridesIncludingFalse(t *testing.T) {
	body := relativeBody + "logging:\n  level: Debug\n  rotate:\n    max_files: 7\n    compress: false\n"
	c, err := Load(writeConfig(t, t.TempDir(), body))
	if err != nil {
		t.Fatal(err)
	}
	if c.Logging.Level != "debug" || c.Logging.MaxFiles != 7 || c.Logging.Compress {
		t.Fatalf("overrides not applied: %+v", c.Logging)
	}
	if c.Logging.MaxAgeDays != 180 {
		t.Fatal("unset value lost its default")
	}
}

func TestInvalidConfigsAreRejected(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"unknown field":   {relativeBody + "colour: red\n", "colour"},
		"missing data":    {strings.Replace(relativeBody, "  data_root: ../data\n", "", 1), "paths.data_root"},
		"bad level":       {relativeBody + "logging:\n  level: loud\n", "logging.level"},
		"zero rotation":   {relativeBody + "logging:\n  rotate:\n    max_files: 0\n", "max_files"},
		"negative rotate": {relativeBody + "logging:\n  rotate:\n    max_size_mb: -5\n", "max_size_mb"},
	}
	for name, c := range cases {
		_, err := Load(writeConfig(t, t.TempDir(), c.body))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error naming %q", name, err, c.want)
		}
	}
}

func TestCheckFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "config")
	path := writeConfig(t, dir, relativeBody)
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.CheckFiles(); err == nil {
		t.Fatal("missing files accepted")
	}
	for _, f := range []string{"devices.yaml", "tasks.yaml", "credentials.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "profiles"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckFiles(); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(dir, "credentials.yaml"))
	if err := c.CheckFiles(); err == nil || !strings.Contains(err.Error(), "files.credentials") {
		t.Fatalf("missing credentials not reported by name: %v", err)
	}
}

func TestFindOrder(t *testing.T) {
	d := t.TempDir()
	mk := func(name string) string {
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	flagFile, envFile, local := mk("flag.yaml"), mk("env.yaml"), mk("local.yaml")
	missing := filepath.Join(d, "missing.yaml")

	if got, _ := FindIn(flagFile, envFile, []string{local}); got != flagFile {
		t.Errorf("flag should win, got %s", got)
	}
	if got, _ := FindIn("", envFile, []string{local}); got != envFile {
		t.Errorf("variable should win over defaults, got %s", got)
	}
	if got, _ := FindIn("", "", []string{missing, local}); got != local {
		t.Errorf("first existing default should be used, got %s", got)
	}
	if _, err := FindIn(missing, "", []string{local}); err == nil {
		t.Error("a missing --config file must not fall through to a default")
	}
	if _, err := FindIn("", missing, []string{local}); err == nil {
		t.Error("a missing NETVAULT_CONFIG file must not fall through to a default")
	}
	if _, err := FindIn("", "", []string{missing}); err == nil {
		t.Error("no config at all must be an error")
	}
}