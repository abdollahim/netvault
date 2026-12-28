// Package credentials loads device logins from a file kept outside the
// repository. Secrets never appear in printed or logged values.
package credentials

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"runtime"

	"gopkg.in/yaml.v3"
)

// ErrNoCredential is returned when no login is defined for a brand.
var ErrNoCredential = errors.New("no credential for brand")

// Credential is the login for one brand. String and GoString hide the
// secrets, so printing or logging a Credential never reveals them.
type Credential struct {
	Username       string `yaml:"username"`
	Password       string `yaml:"password"`
	EnablePassword string `yaml:"enable_password"`
}

// String hides the secrets.
func (Credential) String() string { return "credential[redacted]" }

// GoString hides the secrets for %#v.
func (Credential) GoString() string { return "credential[redacted]" }

type file struct {
	Brands map[string]Credential `yaml:"brands"`
}

// Store holds credentials by brand name.
type Store struct {
	brands map[string]Credential
}

// Load reads and validates a credentials file. On Linux it refuses a file
// that group or others can read. Error messages name fields and brands,
// never values.
func Load(path string) (*Store, error) {
	if err := checkMode(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read credentials: %w", err)
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("parse credentials %s: %w", path, err)
	}
	if len(f.Brands) == 0 {
		return nil, errors.New("credentials: no brands defined")
	}
	for name, c := range f.Brands {
		if c.Username == "" || c.Password == "" {
			return nil, fmt.Errorf("credentials: brand %q needs username and password", name)
		}
	}
	return &Store{brands: f.Brands}, nil
}

// Get returns the credential for a brand.
func (s *Store) Get(brand string) (Credential, error) {
	c, ok := s.brands[brand]
	if !ok {
		return Credential{}, fmt.Errorf("%w: %s", ErrNoCredential, brand)
	}
	return c, nil
}

// checkMode refuses a credentials file that others can read. Windows file
// modes cannot express this, so the check applies on Linux and macOS only.
func checkMode(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("credentials file: %w", err)
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("credentials file %s is readable by group or others (mode %o); run chmod 600", path, perm)
	}
	return nil
}