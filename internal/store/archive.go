package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// FileRecord describes one stored output. Paths are relative to the data root
// and use forward slashes, so a record stays valid when the data moves.
type FileRecord struct {
	Command string `json:"command"`
	Group   string `json:"group"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
}

// Archive writes command outputs under the data root.
type Archive struct{ Layout Layout }

// NewArchive returns an archive for the data root.
func NewArchive(root string) *Archive { return &Archive{Layout: Layout{Root: root}} }

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// CommandSlug turns a command into a file name part: "show running-config"
// becomes "show-running-config".
func CommandSlug(command string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(command), "-"), "-")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	if s == "" {
		return "command"
	}
	return s
}

// safePart rejects a name that could escape its folder.
func safePart(kind, s string) error {
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, `/\:`) || strings.ContainsRune(s, 0) {
		return fmt.Errorf("%s name %q cannot be used as a path", kind, s)
	}
	return nil
}

// writeTemp writes data to a new file in tmpDir, flushes it to disk, and
// returns the file name.
func writeTemp(tmpDir string, data []byte) (string, error) {
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(tmpDir, "w-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(name)
		return "", werr
	}
	return name, nil
}

// Write stores one command output and returns its record. An existing file is
// never replaced: a name collision gets a numeric suffix.
func (a *Archive) Write(task, device, command, group string, when time.Time, data []byte) (FileRecord, error) {
	if err := safePart("task", task); err != nil {
		return FileRecord{}, err
	}
	if err := safePart("device", device); err != nil {
		return FileRecord{}, err
	}
	dir := filepath.Join(a.Layout.Archive(), task, device,
		when.Format("2006"), when.Format("01"), when.Format("02"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return FileRecord{}, fmt.Errorf("create archive folder: %w", err)
	}
	tmp, err := writeTemp(a.Layout.Tmp(), data)
	if err != nil {
		return FileRecord{}, fmt.Errorf("write output: %w", err)
	}
	defer os.Remove(tmp) // the final name is a second link to the same file

	base := fmt.Sprintf("%s__%s__%s", device, CommandSlug(command), when.Format("20060102-150405"))
	for i := 1; i <= 100; i++ {
		name := base + ".txt"
		if i > 1 {
			name = fmt.Sprintf("%s-%d.txt", base, i)
		}
		final := filepath.Join(dir, name)
		err := os.Link(tmp, final)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return FileRecord{}, fmt.Errorf("store output: %w", err)
		}
		rel, err := filepath.Rel(a.Layout.Root, final)
		if err != nil {
			return FileRecord{}, err
		}
		sum := sha256.Sum256(data)
		return FileRecord{
			Command: command,
			Group:   group,
			Path:    filepath.ToSlash(rel),
			Size:    int64(len(data)),
			SHA256:  hex.EncodeToString(sum[:]),
		}, nil
	}
	return FileRecord{}, fmt.Errorf("store output: too many files named %s", base)
}

// Verify checks a stored file against its record.
func (a *Archive) Verify(rec FileRecord) error {
	local := filepath.FromSlash(rec.Path)
	if !filepath.IsLocal(local) {
		return fmt.Errorf("record path %q is outside the data root", rec.Path)
	}
	f, err := os.Open(filepath.Join(a.Layout.Root, local))
	if err != nil {
		return fmt.Errorf("verify %s: %w", rec.Path, err)
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return fmt.Errorf("verify %s: %w", rec.Path, err)
	}
	if n != rec.Size {
		return fmt.Errorf("verify %s: size is %d, record says %d", rec.Path, n, rec.Size)
	}
	if hex.EncodeToString(h.Sum(nil)) != rec.SHA256 {
		return fmt.Errorf("verify %s: checksum does not match the record", rec.Path)
	}
	return nil
}