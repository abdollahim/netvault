package runner

import (
	"strings"

	"netvault/internal/profile"
)

// errorWindow is how many leading non-empty lines are searched for error
// patterns. Device errors appear at the start of the output, and a log line
// deep in a long output must not count as an error.
const errorWindow = 5

// CheckOutput validates the output of one command against the brand profile.
// It returns ClassNone when the output is acceptable. The message never
// contains the output itself, because output can be sensitive.
func CheckOutput(p *profile.Profile, command, output string) (FailureClass, string) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return ClassIncomplete, "command returned no output"
	}

	lines := strings.Split(strings.ReplaceAll(trimmed, "\r", ""), "\n")
	checked := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		for _, pat := range p.ErrorPatterns {
			if strings.Contains(line, pat) {
				return ClassDevice, "device reported an error for the command"
			}
		}
		if checked++; checked >= errorWindow {
			break
		}
	}

	if strings.Contains(command, "|") {
		return ClassNone, ""
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	for _, rule := range p.Completeness {
		if !strings.HasPrefix(command, rule.CommandPrefix) {
			continue
		}
		if rule.Contains != "" && !strings.Contains(output, rule.Contains) {
			return ClassIncomplete, "output is missing the expected header"
		}
		if rule.LastLine != "" && last != rule.LastLine {
			return ClassIncomplete, "output does not end with the expected last line"
		}
	}
	return ClassNone, ""
}