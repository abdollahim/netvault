// Command spike is a throwaway tool. It runs one task on one device through
// the runner and prints a summary without any command output.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"netvault/internal/config"
	"netvault/internal/credentials"
	"netvault/internal/domain"
	"netvault/internal/profile"
	"netvault/internal/runner"
)

func main() {
	devFile := flag.String("devices", "config/devices.yaml", "device inventory")
	taskFile := flag.String("tasks", "config/tasks.yaml", "task definitions")
	credFile := flag.String("creds", "config/credentials.yaml", "credentials file")
	profDir := flag.String("profiles", "profiles", "directory of brand profiles")
	pinDir := flag.String("pins", "local/pins", "directory for host key pins")
	devName := flag.String("device", "", "device name (required)")
	taskName := flag.String("task", "", "task name (required)")
	flag.Parse()

	if *devName == "" || *taskName == "" {
		fail("-device and -task are required")
	}
	devices, err := config.LoadDevices(*devFile)
	check(err)
	tasks, err := config.LoadTasks(*taskFile)
	check(err)
	store, err := credentials.Load(*credFile)
	check(err)
	profiles, err := loadProfiles(*profDir)
	check(err)

	var dev *domain.Device
	for i := range devices {
		if devices[i].Name == *devName {
			dev = &devices[i]
		}
	}
	var task *domain.Task
	for i := range tasks {
		if tasks[i].Name == *taskName {
			task = &tasks[i]
		}
	}
	if dev == nil {
		fail(fmt.Sprintf("device %q is not in %s", *devName, *devFile))
	}
	if task == nil {
		fail(fmt.Sprintf("task %q is not in %s", *taskName, *taskFile))
	}
	if !dev.Status.Collectable() {
		fail(fmt.Sprintf("device %q has status %q and is skipped", dev.Name, dev.Status))
	}
	check(os.MkdirAll(*pinDir, 0o700))

	r := &runner.Runner{Profiles: profiles, Credentials: store, PinDir: *pinDir}
	res := r.Run(*dev, *task)

	fmt.Println(res)
	for _, c := range res.Commands {
		fmt.Printf("  %-60v %6s", c, c.Duration.Round(10*1e6))
		if c.Message != "" {
			fmt.Printf("  %s", c.Message)
		}
		fmt.Println()
	}
	if !res.OK() {
		fmt.Printf("failed: %s: %s (retryable: %v)\n", res.Class, res.Message, res.Retryable())
		os.Exit(1)
	}
	fmt.Printf("ok in %s\n", res.Duration.Round(10*1e6))
}

func loadProfiles(dir string) (map[string]*profile.Profile, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	out := map[string]*profile.Profile{}
	for _, f := range files {
		p, err := profile.LoadProfile(f)
		if err != nil {
			return nil, err
		}
		if _, dup := out[p.Name]; dup {
			return nil, fmt.Errorf("two profiles are named %q", p.Name)
		}
		out[p.Name] = p
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no profiles found in %s", dir)
	}
	return out, nil
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "spike:", msg)
	os.Exit(1)
}