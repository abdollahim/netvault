package runner

import (
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"netvault/internal/credentials"
	"netvault/internal/domain"
	"netvault/internal/profile"
	"netvault/internal/transport"
)

// CommandResult is the outcome of one command in a task.
type CommandResult struct {
	Command  string
	Group    domain.CommandGroup
	Ran      bool
	Class    FailureClass
	Message  string
	Duration time.Duration
	// Output is kept only when the command passed every check, so a partial
	// or invalid output never reaches the archive.
	Output string
}

// String and GoString hide the output, so printing a result never reveals it.
func (c CommandResult) String() string {
	state := "not run"
	switch {
	case c.Ran && c.Class == ClassNone:
		state = "ok"
	case c.Ran:
		state = string(c.Class)
	}
	return fmt.Sprintf("%q %s (%d bytes)", c.Command, state, len(c.Output))
}

// GoString hides the output for %#v.
func (c CommandResult) GoString() string { return c.String() }

// Result is the outcome of running one task on one device.
type Result struct {
	Device   string
	Task     string
	Started  time.Time
	Duration time.Duration
	// Class and Message describe the first failure, or ClassNone on success.
	Class    FailureClass
	Message  string
	Commands []CommandResult
}

// OK reports whether every step succeeded.
func (r Result) OK() bool { return r.Class == ClassNone }

// Retryable reports whether any failure in the result is worth retrying.
func (r Result) Retryable() bool {
	if r.Class.Retryable() {
		return true
	}
	for _, c := range r.Commands {
		if c.Class.Retryable() {
			return true
		}
	}
	return false
}

// String summarizes the result without any output text.
func (r Result) String() string {
	return fmt.Sprintf("%s/%s class=%q commands=%d", r.Device, r.Task, r.Class, len(r.Commands))
}

// GoString hides the output for %#v.
func (r Result) GoString() string { return r.String() }

func (r *Result) fail(class FailureClass, msg string) {
	if r.Class == ClassNone {
		r.Class = class
		r.Message = msg
	}
}

// Runner runs tasks on devices.
type Runner struct {
	Profiles    map[string]*profile.Profile // by brand name
	Credentials *credentials.Store
	PinDir      string // host key pins, one file per device
	Port        int    // 0 means 22
}

// Run connects to a device and runs every command of the task in order.
// Connection-level failures stop the run. A command whose output fails its
// checks is recorded and the next command still runs.
func (r *Runner) Run(dev domain.Device, task domain.Task) (res Result) {
	res = Result{Device: dev.Name, Task: task.Name, Started: time.Now()}
	for _, c := range task.Commands {
		res.Commands = append(res.Commands, CommandResult{Command: c.Command, Group: c.Group})
	}
	defer func() { res.Duration = time.Since(res.Started) }()

	prof, ok := r.Profiles[dev.Brand]
	if !ok {
		res.fail(ClassConfig, fmt.Sprintf("no profile for brand %q", dev.Brand))
		return res
	}
	cred, err := r.Credentials.Get(dev.Brand)
	if err != nil {
		res.fail(Classify(err), err.Error())
		return res
	}
	userRe, err := regexp.Compile(prof.Prompt.UserExec)
	if err != nil {
		res.fail(ClassConfig, "prompt.user_exec: "+err.Error())
		return res
	}

	port := r.Port
	if port == 0 {
		port = 22
	}
	addr := net.JoinHostPort(dev.Address, strconv.Itoa(port))
	pin := filepath.Join(r.PinDir, dev.Name+".pin")

	client, err := transport.Dial(addr,
		transport.ClientConfigFromProfile(prof, cred.Username, cred.Password, transport.PinnedHostKey(pin)))
	if err != nil {
		res.fail(Classify(err), err.Error())
		return res
	}
	defer client.Close()

	sh, err := transport.OpenShell(client, prof)
	if err != nil {
		res.fail(Classify(err), err.Error())
		return res
	}
	defer sh.Close()

	prompt, err := sh.Sync(prof.PromptTimeout())
	if err != nil {
		res.fail(Classify(err), "login prompt: "+err.Error())
		return res
	}
	if userRe.MatchString(prompt) {
		if cred.EnablePassword == "" {
			res.fail(ClassConfig, fmt.Sprintf("device needs enable mode but brand %q has no enable_password", dev.Brand))
			return res
		}
		if err := sh.Enable(cred.EnablePassword, prof.PromptTimeout()); err != nil {
			res.fail(Classify(err), err.Error())
			return res
		}
	}
	for _, setup := range prof.Setup {
		if _, err := sh.Run(setup, prof.PromptTimeout()); err != nil {
			res.fail(Classify(err), fmt.Sprintf("setup %q: %v", setup, err))
			return res
		}
	}

	for i, c := range task.Commands {
		cr := &res.Commands[i]
		start := time.Now()
		out, err := sh.Run(c.Command, prof.CommandTimeout())
		cr.Ran = true
		cr.Duration = time.Since(start)
		if err != nil {
			cr.Class = Classify(err)
			cr.Message = err.Error()
			res.fail(cr.Class, cr.Message)
			return res // the connection is no longer trustworthy
		}
		if class, msg := CheckOutput(prof, c.Command, out); class != ClassNone {
			cr.Class = class
			cr.Message = msg
			res.fail(class, msg)
			continue
		}
		cr.Output = out
	}
	return res
}