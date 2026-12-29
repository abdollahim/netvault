// Package store manages the data directory: its layout, its marker file, and
// the files written under it.
package store

import (
	"fmt"
	"os"
	"path/filepath"
)

// MarkerName is the file that proves a directory is a netvault data root.
// Without it the service refuses to start, which catches a volume that is
// not mounted, and a path that was never prepared with "netvault init".
const MarkerName = ".netvault-data"

// Layout names the folders under a data root.
type Layout struct{ Root string }

func (l Layout) Marker() string  { return filepath.Join(l.Root, MarkerName) }
func (l Layout) Archive() string { return filepath.Join(l.Root, "archive") }
func (l Layout) Runs() string    { return filepath.Join(l.Root, "runs") }
func (l Layout) Repos() string   { return filepath.Join(l.Root, "repos") }
func (l Layout) Retired() string { return filepath.Join(l.Root, "retired") }
func (l Layout) Pins() string    { return filepath.Join(l.Root, "pins") }

// Tmp holds in-progress writes. It lives inside the data root so that the
// final rename stays on one filesystem and stays atomic.
func (l Layout) Tmp() string { return filepath.Join(l.Root, ".tmp") }

func (l Layout) dirs() []string {
	return []string{l.Archive(), l.Runs(), l.Repos(), l.Retired(), l.Pins(), l.Tmp()}
}

// Init prepares a data root: it creates the folders and the marker. It is
// safe to run again. It refuses a folder that already holds other files and
// has no marker, so it cannot be pointed at the wrong place by mistake. The
// lost+found folder of a freshly formatted volume does not count.
func Init(root string) error {
	l := Layout{Root: root}
	info, err := os.Stat(root)
	switch {
	case os.IsNotExist(err):
		// created below
	case err != nil:
		return fmt.Errorf("data_root: %w", err)
	case !info.IsDir():
		return fmt.Errorf("data_root %s is not a directory", root)
	default:
		if _, err := os.Stat(l.Marker()); os.IsNotExist(err) {
			entries, err := os.ReadDir(root)
			if err != nil {
				return fmt.Errorf("data_root: %w", err)
			}
			for _, e := range entries {
				if e.Name() != "lost+found" {
					return fmt.Errorf("data_root %s is not empty and has no %s marker; refusing to use it", root, MarkerName)
				}
			}
		}
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create data_root: %w", err)
	}
	for _, d := range l.dirs() {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", d, err)
		}
	}
	if _, err := os.Stat(l.Marker()); os.IsNotExist(err) {
		if err := os.WriteFile(l.Marker(), []byte("netvault data directory\n"), 0o600); err != nil {
			return fmt.Errorf("write marker: %w", err)
		}
	}
	return nil
}

// Check verifies that a data root is ready for use.
func Check(root string) error {
	l := Layout{Root: root}
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("data_root %s: %w; run netvault init", root, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("data_root %s is not a directory", root)
	}
	if _, err := os.Stat(l.Marker()); err != nil {
		return fmt.Errorf("data_root %s has no %s marker: the volume may not be mounted, or netvault init was not run", root, MarkerName)
	}
	for _, d := range l.dirs() {
		if _, err := os.Stat(d); err != nil {
			return fmt.Errorf("data_root folder missing: %s; run netvault init", filepath.Base(d))
		}
	}
	return nil
}