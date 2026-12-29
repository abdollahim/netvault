package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// DeviceState is where one device stands within a run.
type DeviceState string

const (
	StatePending    DeviceState = "pending"
	StateInProgress DeviceState = "in_progress"
	StateSucceeded  DeviceState = "succeeded"
	StateUnfinished DeviceState = "unfinished"
)

// DeviceRecord is the state of one device in a run, with the files stored for it.
type DeviceRecord struct {
	Device   string       `json:"device"`
	State    DeviceState  `json:"state"`
	Attempts int          `json:"attempts"`
	Class    string       `json:"last_class,omitempty"`
	Message  string       `json:"last_message,omitempty"`
	Files    []FileRecord `json:"files,omitempty"`
	Updated  time.Time    `json:"updated"`
}

// RunRecord is the saved state of one run. It is also the manifest of the
// files the run stored.
type RunRecord struct {
	ID       string         `json:"id"`
	Schedule string         `json:"schedule"`
	Task     string         `json:"task"`
	Started  time.Time      `json:"started"`
	Devices  []DeviceRecord `json:"devices"`
}

// NewRunID returns the run ID for a start time.
func NewRunID(started time.Time) string { return started.Format("20060102-150405") }

// NewRunRecord starts a record with every device pending.
func NewRunRecord(schedule, task string, started time.Time, devices []string) *RunRecord {
	r := &RunRecord{ID: NewRunID(started), Schedule: schedule, Task: task, Started: started}
	for _, d := range devices {
		r.Devices = append(r.Devices, DeviceRecord{Device: d, State: StatePending, Updated: started})
	}
	return r
}

// Device returns the record of a device, or nil if the run does not include it.
func (r *RunRecord) Device(name string) *DeviceRecord {
	for i := range r.Devices {
		if r.Devices[i].Device == name {
			return &r.Devices[i]
		}
	}
	return nil
}

func (r *RunRecord) path(l Layout) (string, error) {
	if err := safePart("schedule", r.Schedule); err != nil {
		return "", err
	}
	if err := safePart("run id", r.ID); err != nil {
		return "", err
	}
	return filepath.Join(l.Runs(), r.Schedule, r.ID+".json"), nil
}

// Save writes the record atomically: the previous version stays intact until
// the new one is complete on disk.
func (r *RunRecord) Save(l Layout) error {
	final, err := r.path(l)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("encode run record: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		return fmt.Errorf("create run folder: %w", err)
	}
	tmp, err := writeTemp(l.Tmp(), append(data, '\n'))
	if err != nil {
		return fmt.Errorf("write run record: %w", err)
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("save run record: %w", err)
	}
	return nil
}

// LoadRunRecord reads a saved run record. Unknown fields are rejected.
func LoadRunRecord(l Layout, schedule, id string) (*RunRecord, error) {
	probe := RunRecord{ID: id, Schedule: schedule}
	path, err := probe.path(l)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read run record: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r RunRecord
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("parse run record %s: %w", path, err)
	}
	return &r, nil
}