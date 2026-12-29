package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config is the loaded and validated main configuration. Every path is
// absolute: relative paths in the file are resolved against the folder that
// contains the file, so the result does not depend on where the program
// is started.
type Config struct {
	Path        string // the config file itself
	DataRoot    string
	LogDir      string
	Devices     string
	Tasks       string
	Credentials string
	Profiles    string
	Logging     LoggingConfig
}

// LoggingConfig holds the log level and the rotation settings used to
// generate the logrotate file.
type LoggingConfig struct {
	Level      string
	MaxSizeMB  int
	MaxAgeDays int
	MaxFiles   int
	Compress   bool
}

// rawConfig mirrors the file. Logging values are pointers so that a missing
// value can be told apart from an explicit zero or false.
type rawConfig struct {
	Paths struct {
		DataRoot string `yaml:"data_root"`
		LogDir   string `yaml:"log_dir"`
	} `yaml:"paths"`
	Files struct {
		Devices     string `yaml:"devices"`
		Tasks       string `yaml:"tasks"`
		Credentials string `yaml:"credentials"`
		Profiles    string `yaml:"profiles"`
	} `yaml:"files"`
	Logging struct {
		Level  *string `yaml:"level"`
		Rotate struct {
			MaxSizeMB  *int  `yaml:"max_size_mb"`
			MaxAgeDays *int  `yaml:"max_age_days"`
			MaxFiles   *int  `yaml:"max_files"`
			Compress   *bool `yaml:"compress"`
		} `yaml:"rotate"`
	} `yaml:"logging"`
}

var logLevels = map[string]bool{"debug": true, "info": true, "warn": true, "error": true}

// Load reads and validates the main configuration file. It checks values,
// not whether the files and folders exist: CheckFiles does that.
func Load(path string) (*Config, error) {
	var raw rawConfig
	if err := decodeStrict(path, &raw); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("config path: %w", err)
	}
	dir := filepath.Dir(abs)
	resolve := func(p string) string {
		if p == "" {
			return ""
		}
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(dir, p)
	}

	c := &Config{
		Path:        abs,
		DataRoot:    resolve(raw.Paths.DataRoot),
		LogDir:      resolve(raw.Paths.LogDir),
		Devices:     resolve(raw.Files.Devices),
		Tasks:       resolve(raw.Files.Tasks),
		Credentials: resolve(raw.Files.Credentials),
		Profiles:    resolve(raw.Files.Profiles),
		Logging: LoggingConfig{
			Level: "info", MaxSizeMB: 100, MaxAgeDays: 180, MaxFiles: 50, Compress: true,
		},
	}

	required := []struct{ name, value string }{
		{"paths.data_root", c.DataRoot},
		{"paths.log_dir", c.LogDir},
		{"files.devices", c.Devices},
		{"files.tasks", c.Tasks},
		{"files.credentials", c.Credentials},
		{"files.profiles", c.Profiles},
	}
	for _, r := range required {
		if r.value == "" {
			return nil, fmt.Errorf("config %s: %s is required", path, r.name)
		}
	}

	if raw.Logging.Level != nil {
		c.Logging.Level = strings.ToLower(*raw.Logging.Level)
	}
	if !logLevels[c.Logging.Level] {
		return nil, fmt.Errorf("config %s: logging.level %q must be debug, info, warn, or error", path, c.Logging.Level)
	}
	positive := []struct {
		name string
		in   *int
		out  *int
	}{
		{"logging.rotate.max_size_mb", raw.Logging.Rotate.MaxSizeMB, &c.Logging.MaxSizeMB},
		{"logging.rotate.max_age_days", raw.Logging.Rotate.MaxAgeDays, &c.Logging.MaxAgeDays},
		{"logging.rotate.max_files", raw.Logging.Rotate.MaxFiles, &c.Logging.MaxFiles},
	}
	for _, p := range positive {
		if p.in == nil {
			continue
		}
		if *p.in <= 0 {
			return nil, fmt.Errorf("config %s: %s must be positive", path, p.name)
		}
		*p.out = *p.in
	}
	if raw.Logging.Rotate.Compress != nil {
		c.Logging.Compress = *raw.Logging.Rotate.Compress
	}
	return c, nil
}

// CheckFiles verifies that the referenced files and the profiles folder exist.
func (c *Config) CheckFiles() error {
	items := []struct {
		name string
		path string
		dir  bool
	}{
		{"files.devices", c.Devices, false},
		{"files.tasks", c.Tasks, false},
		{"files.credentials", c.Credentials, false},
		{"files.profiles", c.Profiles, true},
	}
	for _, it := range items {
		info, err := os.Stat(it.path)
		if err != nil {
			return fmt.Errorf("%s: %w", it.name, err)
		}
		if info.IsDir() != it.dir {
			want := "a file"
			if it.dir {
				want = "a folder"
			}
			return fmt.Errorf("%s: %s is not %s", it.name, it.path, want)
		}
	}
	return nil
}

var defaultCandidates = []string{"config/config.yaml", "/etc/netvault/config.yaml"}

// Find returns the config file to use: the --config value, then the
// NETVAULT_CONFIG variable, then config/config.yaml, then
// /etc/netvault/config.yaml.
func Find(flagValue string) (string, error) {
	return FindIn(flagValue, os.Getenv("NETVAULT_CONFIG"), defaultCandidates)
}

// FindIn is Find with the environment value and the candidates given
// explicitly. A file named by the flag or the variable must exist: it is an
// error if it does not, and the search never falls through to a default.
func FindIn(flagValue, envValue string, candidates []string) (string, error) {
	explicit := []struct{ source, path string }{
		{"--config", flagValue},
		{"NETVAULT_CONFIG", envValue},
	}
	for _, e := range explicit {
		if e.path == "" {
			continue
		}
		if _, err := os.Stat(e.path); err != nil {
			return "", fmt.Errorf("%s: %w", e.source, err)
		}
		return e.path, nil
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("no config file found; tried %s", strings.Join(candidates, ", "))
}