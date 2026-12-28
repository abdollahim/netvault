package runner

import (
	"strings"
	"testing"

	"netvault/internal/profile"
)

func TestCheckOutput(t *testing.T) {
	p, err := profile.LoadProfile("../../profiles/cisco-ios.yaml")
	if err != nil {
		t.Fatal(err)
	}
	whole := "Building configuration...\n\nCurrent configuration : 120 bytes\n!\nend\n"
	deep := strings.Repeat("log line\n", 10) + "% Invalid input detected\n"

	cases := []struct {
		name, command, output string
		want                  FailureClass
	}{
		{"whole config", "show running-config", whole, ClassNone},
		{"truncated config", "show running-config", "Current configuration : 12 bytes\nhostname sw1\n", ClassIncomplete},
		{"missing header", "show running-config", "hostname sw1\n!\nend\n", ClassIncomplete},
		{"empty", "show version", "  \n", ClassIncomplete},
		{"invalid input", "show bogus", "    ^\n% Invalid input detected at '^' marker.\n", ClassDevice},
		{"plain output", "show clock", "12:00:00.000 UTC Mon Jan 1 2026\n", ClassNone},
		{"error text deep in output", "show logging", deep, ClassNone},
		{"filtered command skips completeness", "show running-config | include hostname", "hostname sw1\n", ClassNone},
	}
	for _, c := range cases {
		got, msg := CheckOutput(p, c.command, c.output)
		if got != c.want {
			t.Errorf("%s: got %q (%s), want %q", c.name, got, msg, c.want)
		}
		if strings.Contains(msg, "hostname") || strings.Contains(msg, "Current configuration") {
			t.Errorf("%s: message leaks output text: %q", c.name, msg)
		}
	}
}