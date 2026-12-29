package examples

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Private address ranges identify a site. Committed examples must use
// documentation addresses such as 192.0.2.10.
var privateAddresses = []*regexp.Regexp{
	regexp.MustCompile(`\b10\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`),
	regexp.MustCompile(`\b192\.168\.\d{1,3}\.\d{1,3}\b`),
	regexp.MustCompile(`\b172\.(1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3}\b`),
}

// systemPath finds absolute system paths. Only netvault's own standard
// install locations are allowed in examples.
var systemPath = regexp.MustCompile(`/(?:var|etc|opt|home|usr|root|mnt)/[^\s"'#]*`)

var allowedPaths = []string{
	"/etc/netvault",
	"/var/lib/netvault",
	"/var/log/netvault",
	"/opt/netvault",
}

func allowed(path string) bool {
	for _, a := range allowedPaths {
		if path == a || strings.HasPrefix(path, a+"/") {
			return true
		}
	}
	return false
}

func TestExamplesContainNoSiteData(t *testing.T) {
	files, err := filepath.Glob("*.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no example files found")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, re := range privateAddresses {
			if m := re.Find(data); m != nil {
				t.Errorf("%s contains %q; use a documentation address", f, m)
			}
		}
		for _, m := range systemPath.FindAll(data, -1) {
			if !allowed(string(m)) {
				t.Errorf("%s contains the path %q; only netvault's own paths are allowed", f, m)
			}
		}
	}
}

func TestPathAllowList(t *testing.T) {
	for _, p := range []string{"/etc/netvault", "/etc/netvault/devices.yaml", "/var/lib/netvault", "/opt/netvault/profiles"} {
		if !allowed(p) {
			t.Errorf("%q should be allowed", p)
		}
	}
	for _, p := range []string{"/etc/passwd", "/var/lib/other", "/home/alice/x", "/etc/netvaultx/y"} {
		if allowed(p) {
			t.Errorf("%q should be rejected", p)
		}
	}
}