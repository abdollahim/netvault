// Package domain defines the core types shared by every layer: devices,
// tasks, and commands, with their validation rules.
package domain

import (
	"fmt"
	"net"
	"regexp"
	"strings"
	"unicode"
)

// Status says whether a device takes part in runs.
type Status string

const (
	StatusActive      Status = "active"
	StatusMaintenance Status = "maintenance"
	StatusRepair      Status = "repair"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	return s == StatusActive || s == StatusMaintenance || s == StatusRepair
}

// Collectable reports whether runs should connect to a device with this status.
func (s Status) Collectable() bool { return s == StatusActive }

// Device is one network device in the inventory.
type Device struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
	Brand   string `yaml:"brand"`
	Group   string `yaml:"group"`
	Status  Status `yaml:"status"`
}

// CommandGroup decides how a command's output is stored.
type CommandGroup string

const (
	// GroupArchive output is normalized, stored, and tracked in git.
	GroupArchive CommandGroup = "archive"
	// GroupRaw output is stored per run and never tracked in git.
	GroupRaw CommandGroup = "raw"
)

// Valid reports whether g is a known group.
func (g CommandGroup) Valid() bool { return g == GroupArchive || g == GroupRaw }

// Command is one command to run and how to store its output.
type Command struct {
	Command string       `yaml:"command"`
	Group   CommandGroup `yaml:"group"`
}

// Task is an ordered list of commands run together.
type Task struct {
	Name     string    `yaml:"name"`
	Commands []Command `yaml:"commands"`
}

var (
	// Names become file and git paths, so they are restricted.
	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
)

// Validate checks a device. An empty status defaults to active.
func (d *Device) Validate() error {
	if !nameRe.MatchString(d.Name) {
		return fmt.Errorf("device name %q is not valid: use letters, digits, dot, dash, or underscore", d.Name)
	}
	if d.Address == "" {
		return fmt.Errorf("device %q: address is required", d.Name)
	}
	if net.ParseIP(d.Address) == nil && !hostRe.MatchString(d.Address) {
		return fmt.Errorf("device %q: address is not an IP address or host name", d.Name)
	}
	if d.Brand == "" {
		return fmt.Errorf("device %q: brand is required", d.Name)
	}
	if !nameRe.MatchString(d.Group) {
		return fmt.Errorf("device %q: group %q is not valid", d.Name, d.Group)
	}
	if d.Status == "" {
		d.Status = StatusActive
	}
	if !d.Status.Valid() {
		return fmt.Errorf("device %q: status %q must be active, maintenance, or repair", d.Name, d.Status)
	}
	return nil
}

// ValidateDevices checks every device and rejects duplicate names and addresses.
func ValidateDevices(devs []Device) error {
	names := map[string]bool{}
	addrs := map[string]string{}
	for i := range devs {
		if err := devs[i].Validate(); err != nil {
			return err
		}
		d := devs[i]
		if names[d.Name] {
			return fmt.Errorf("duplicate device name %q", d.Name)
		}
		names[d.Name] = true
		if other, ok := addrs[d.Address]; ok {
			return fmt.Errorf("devices %q and %q share the address %s", other, d.Name, d.Address)
		}
		addrs[d.Address] = d.Name
	}
	return nil
}

// Validate checks a task. Commands must be single lines without control
// characters, because each one is sent to the device shell as typed text.
func (t *Task) Validate() error {
	if !nameRe.MatchString(t.Name) {
		return fmt.Errorf("task name %q is not valid: use letters, digits, dot, dash, or underscore", t.Name)
	}
	if len(t.Commands) == 0 {
		return fmt.Errorf("task %q has no commands", t.Name)
	}
	seen := map[string]bool{}
	for i, c := range t.Commands {
		if strings.TrimSpace(c.Command) == "" {
			return fmt.Errorf("task %q: command %d is empty", t.Name, i+1)
		}
		for _, r := range c.Command {
			if unicode.IsControl(r) {
				return fmt.Errorf("task %q: command %d contains a control character", t.Name, i+1)
			}
		}
		if !c.Group.Valid() {
			return fmt.Errorf("task %q: command %d has group %q, want archive or raw", t.Name, i+1, c.Group)
		}
		if seen[c.Command] {
			return fmt.Errorf("task %q: command %q is listed twice", t.Name, c.Command)
		}
		seen[c.Command] = true
	}
	return nil
}

// ValidateTasks checks every task and rejects duplicate names.
func ValidateTasks(tasks []Task) error {
	names := map[string]bool{}
	for i := range tasks {
		if err := tasks[i].Validate(); err != nil {
			return err
		}
		if names[tasks[i].Name] {
			return fmt.Errorf("duplicate task name %q", tasks[i].Name)
		}
		names[tasks[i].Name] = true
	}
	return nil
}