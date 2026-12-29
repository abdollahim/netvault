package service

import (
	"fmt"
	"strings"
	"time"

	"netvault/internal/config"
	"netvault/internal/credentials"
	"netvault/internal/domain"
	"netvault/internal/profile"
	"netvault/internal/runner"
	"netvault/internal/store"
)

// ManualSchedule is the schedule name recorded for runs started by hand.
const ManualSchedule = "manual"

// Env is everything a run needs, loaded and cross-checked.
type Env struct {
	Config      *config.Config
	Devices     []domain.Device
	Tasks       []domain.Task
	Credentials *credentials.Store
	Profiles    map[string]*profile.Profile
}

// LoadEnv loads every file the configuration points to. Every device must
// have a profile and a credential for its brand, so a typo in the device
// file fails here and not in the middle of a run.
func LoadEnv(cfg *config.Config) (*Env, error) {
	if err := cfg.CheckFiles(); err != nil {
		return nil, err
	}
	devices, err := config.LoadDevices(cfg.Devices)
	if err != nil {
		return nil, err
	}
	tasks, err := config.LoadTasks(cfg.Tasks)
	if err != nil {
		return nil, err
	}
	creds, err := credentials.Load(cfg.Credentials)
	if err != nil {
		return nil, err
	}
	profiles, err := profile.LoadDir(cfg.Profiles)
	if err != nil {
		return nil, err
	}
	for _, d := range devices {
		if _, ok := profiles[d.Brand]; !ok {
			return nil, fmt.Errorf("device %q: no profile for brand %q", d.Name, d.Brand)
		}
		if _, err := creds.Get(d.Brand); err != nil {
			return nil, fmt.Errorf("device %q: %w", d.Name, err)
		}
	}
	return &Env{Config: cfg, Devices: devices, Tasks: tasks, Credentials: creds, Profiles: profiles}, nil
}

// Collector runs tasks and stores what they collect.
type Collector struct {
	Env  *Env
	Now  func() time.Time // defaults to time.Now
	Port int              // 0 means 22; tests use a local port
}

// Outcome is the result of one collection. Its text form has no command output.
type Outcome struct {
	RunID   string
	Device  string
	Task    string
	State   store.DeviceState
	Class   string
	Message string
	Files   []store.FileRecord
	Result  runner.Result
}

// Summary describes the outcome without any output text.
func (o *Outcome) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "run %s: %s/%s %s", o.RunID, o.Device, o.Task, o.State)
	if o.Class != "" {
		fmt.Fprintf(&b, " (%s: %s)", o.Class, o.Message)
	}
	b.WriteString("\n")
	for _, f := range o.Files {
		fmt.Fprintf(&b, "  stored    %-8s %9d bytes  %s\n", f.Group, f.Size, f.Path)
	}
	for _, c := range o.Result.Commands {
		if c.Class != runner.ClassNone {
			fmt.Fprintf(&b, "  failed    %s: %s\n", c.Command, c.Class)
		}
	}
	return b.String()
}

// Collect runs a task on a device, stores every output that passed its
// checks, and records the run. An error means the run could not start or its
// record could not be saved. A device that fails is reported as an Outcome
// in the unfinished state, not as an error.
func (c *Collector) Collect(deviceName, taskName string) (*Outcome, error) {
	layout := store.Layout{Root: c.Env.Config.DataRoot}
	if err := store.Check(layout.Root); err != nil {
		return nil, err
	}
	var dev *domain.Device
	for i := range c.Env.Devices {
		if c.Env.Devices[i].Name == deviceName {
			dev = &c.Env.Devices[i]
		}
	}
	if dev == nil {
		return nil, fmt.Errorf("device %q is not in the device file", deviceName)
	}
	var task *domain.Task
	for i := range c.Env.Tasks {
		if c.Env.Tasks[i].Name == taskName {
			task = &c.Env.Tasks[i]
		}
	}
	if task == nil {
		return nil, fmt.Errorf("task %q is not in the task file", taskName)
	}
	if !dev.Status.Collectable() {
		return nil, fmt.Errorf("device %q has status %q and is skipped", dev.Name, dev.Status)
	}

	now := c.Now
	if now == nil {
		now = time.Now
	}
	started := now()

	// The record is saved as in_progress before connecting, so a crash during
	// the run leaves a trace.
	rec := store.NewRunRecord(ManualSchedule, task.Name, started, []string{dev.Name})
	dr := rec.Device(dev.Name)
	dr.State = store.StateInProgress
	dr.Attempts = 1
	dr.Updated = started
	if err := rec.Save(layout); err != nil {
		return nil, err
	}

	r := &runner.Runner{
		Profiles:    c.Env.Profiles,
		Credentials: c.Env.Credentials,
		PinDir:      layout.Pins(),
		Port:        c.Port,
	}
	res := r.Run(*dev, *task)

	archive := store.NewArchive(layout.Root)
	var storeErr error
	for _, cr := range res.Commands {
		if cr.Class != runner.ClassNone || cr.Output == "" {
			continue
		}
		fr, err := archive.Write(task.Name, dev.Name, cr.Command, string(cr.Group), started, []byte(cr.Output))
		if err == nil {
			err = archive.Verify(fr)
		}
		if err != nil {
			storeErr = err
			break
		}
		dr.Files = append(dr.Files, fr)
	}

	switch {
	case storeErr != nil:
		dr.State, dr.Class, dr.Message = store.StateUnfinished, "storage_error", storeErr.Error()
	case res.OK():
		dr.State = store.StateSucceeded
	default:
		dr.State, dr.Class, dr.Message = store.StateUnfinished, string(res.Class), res.Message
	}
	dr.Updated = now()

	out := &Outcome{
		RunID: rec.ID, Device: dev.Name, Task: task.Name,
		State: dr.State, Class: dr.Class, Message: dr.Message,
		Files: dr.Files, Result: res,
	}
	if err := rec.Save(layout); err != nil {
		return out, err
	}
	return out, nil
}