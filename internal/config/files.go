// Package config loads and validates the device and task files.
package config

import (
	"bytes"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"netvault/internal/domain"
)

type devicesFile struct {
	Devices []domain.Device `yaml:"devices"`
}

type tasksFile struct {
	Tasks []domain.Task `yaml:"tasks"`
}

// decodeStrict parses a YAML file and rejects fields it does not know, so a
// misspelled key fails at load time.
func decodeStrict(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// LoadDevices reads and validates the device inventory.
func LoadDevices(path string) ([]domain.Device, error) {
	var f devicesFile
	if err := decodeStrict(path, &f); err != nil {
		return nil, err
	}
	if err := domain.ValidateDevices(f.Devices); err != nil {
		return nil, fmt.Errorf("devices file %s: %w", path, err)
	}
	return f.Devices, nil
}

// LoadTasks reads and validates the task definitions.
func LoadTasks(path string) ([]domain.Task, error) {
	var f tasksFile
	if err := decodeStrict(path, &f); err != nil {
		return nil, err
	}
	if err := domain.ValidateTasks(f.Tasks); err != nil {
		return nil, fmt.Errorf("tasks file %s: %w", path, err)
	}
	return f.Tasks, nil
}