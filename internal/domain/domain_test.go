package domain

import "testing"

func goodDevice() Device {
	return Device{Name: "sw-01", Address: "192.0.2.10", Brand: "cisco-ios", Group: "ST01"}
}

func TestDeviceDefaultsToActive(t *testing.T) {
	d := goodDevice()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if d.Status != StatusActive || !d.Status.Collectable() {
		t.Fatalf("status = %q, want active", d.Status)
	}
}

func TestMaintenanceIsNotCollectable(t *testing.T) {
	if StatusMaintenance.Collectable() || StatusRepair.Collectable() {
		t.Fatal("maintenance and repair devices must be skipped")
	}
}

func TestUnsafeNamesRejected(t *testing.T) {
	for _, name := range []string{"", "../x", "a b", "a/b", `a\b`, ".hidden", "x;y"} {
		d := goodDevice()
		d.Name = name
		if err := d.Validate(); err == nil {
			t.Errorf("device name %q accepted", name)
		}
	}
}

func TestDeviceFieldsRejected(t *testing.T) {
	cases := map[string]func(*Device){
		"address":      func(d *Device) { d.Address = "" },
		"bad address":  func(d *Device) { d.Address = "not an address" },
		"brand":        func(d *Device) { d.Brand = "" },
		"group":        func(d *Device) { d.Group = "a/b" },
		"bad status":   func(d *Device) { d.Status = "broken" },
		"address port": func(d *Device) { d.Address = "192.0.2.10:22" },
	}
	for name, mutate := range cases {
		d := goodDevice()
		mutate(&d)
		if err := d.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestDuplicateDevicesRejected(t *testing.T) {
	a, b := goodDevice(), goodDevice()
	b.Address = "192.0.2.11"
	if err := ValidateDevices([]Device{a, b}); err == nil {
		t.Error("duplicate name accepted")
	}
	b = goodDevice()
	b.Name = "sw-02"
	if err := ValidateDevices([]Device{a, b}); err == nil {
		t.Error("duplicate address accepted")
	}
}

func goodTask() Task {
	return Task{Name: "backup", Commands: []Command{
		{Command: "show running-config", Group: GroupArchive},
		{Command: "show clock", Group: GroupRaw},
	}}
}

func TestTaskValid(t *testing.T) {
	task := goodTask()
	if err := task.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestTaskRejections(t *testing.T) {
	cases := map[string]func(*Task){
		"no commands":     func(k *Task) { k.Commands = nil },
		"empty command":   func(k *Task) { k.Commands[0].Command = "  " },
		"newline":         func(k *Task) { k.Commands[0].Command = "show version\nconfigure terminal" },
		"tab":             func(k *Task) { k.Commands[0].Command = "show\tversion" },
		"unknown group":   func(k *Task) { k.Commands[0].Group = "keep" },
		"duplicate":       func(k *Task) { k.Commands[1].Command = k.Commands[0].Command },
		"unsafe name":     func(k *Task) { k.Name = "../backup" },
	}
	for name, mutate := range cases {
		task := goodTask()
		mutate(&task)
		if err := task.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}