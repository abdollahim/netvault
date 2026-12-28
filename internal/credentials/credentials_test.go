package credentials

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const valid = `brands:
  cisco-ios:
    username: reader
    password: pw-not-real
    enable_password: en-not-real
`

func writeFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadAndGet(t *testing.T) {
	s, err := Load(writeFile(t, valid))
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Get("cisco-ios")
	if err != nil {
		t.Fatal(err)
	}
	if c.Username != "reader" || c.Password != "pw-not-real" || c.EnablePassword != "en-not-real" {
		t.Fatal("credential fields not loaded")
	}
}

func TestUnknownBrand(t *testing.T) {
	s, err := Load(writeFile(t, valid))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("other"); !errors.Is(err, ErrNoCredential) {
		t.Fatalf("got %v, want ErrNoCredential", err)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	_, err := Load(writeFile(t, valid+"    extra: x\n"))
	if err == nil || !strings.Contains(err.Error(), "extra") {
		t.Fatalf("unknown field not reported: %v", err)
	}
}

func TestMissingUsernameNamesBrandNotValues(t *testing.T) {
	body := "brands:\n  cisco-ios:\n    password: pw-not-real\n"
	_, err := Load(writeFile(t, body))
	if err == nil || !strings.Contains(err.Error(), "cisco-ios") {
		t.Fatalf("missing username not reported with the brand: %v", err)
	}
	if strings.Contains(err.Error(), "pw-not-real") {
		t.Fatal("error message leaks a secret")
	}
}

func TestOpenModeRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not checked on Windows")
	}
	p := writeFile(t, valid)
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("group and world readable file accepted")
	}
}

func TestSecretsAreNotPrinted(t *testing.T) {
	s, err := Load(writeFile(t, valid))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := s.Get("cisco-ios")
	out := fmt.Sprintf("%v %+v %#v %s", c, c, c, c)
	if strings.Contains(out, "pw-not-real") || strings.Contains(out, "en-not-real") {
		t.Fatalf("secret printed: %s", out)
	}
}