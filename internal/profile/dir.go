package profile

import (
	"fmt"
	"path/filepath"
)

// LoadDir loads every .yaml profile in a folder, keyed by profile name. A
// folder with no profiles, or two profiles with the same name, is an error.
func LoadDir(dir string) (map[string]*Profile, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	out := map[string]*Profile{}
	for _, f := range files {
		p, err := LoadProfile(f)
		if err != nil {
			return nil, err
		}
		if _, dup := out[p.Name]; dup {
			return nil, fmt.Errorf("two profiles are named %q", p.Name)
		}
		out[p.Name] = p
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no profiles found in %s", dir)
	}
	return out, nil
}