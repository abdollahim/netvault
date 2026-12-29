// Command netvault archives device command output and tracks changes.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"netvault/internal/config"
	"netvault/internal/service"
	"netvault/internal/store"
)

// version is set at build time: go build -ldflags "-X main.version=0.5.0".
var version = "0.0.0-dev"

const usage = `netvault: scheduled SSH collection and change tracking for network devices

Usage:
  netvault [--config FILE] <command> [options]

Commands:
  init      prepare the data directory and the log directory
  collect   run one task on one device and store the output
  version   print the version

Run "netvault collect --help" for the options of a command.

The config file is found from --config, then the NETVAULT_CONFIG variable,
then config/config.yaml, then /etc/netvault/config.yaml.

Options:
`

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("netvault", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	cfgFlag := fs.String("config", "", "config file")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return 2
	}
	switch rest[0] {
	case "version":
		fmt.Println("netvault", version)
		return 0
	case "init":
		return cmdInit(*cfgFlag)
	case "collect":
		return cmdCollect(*cfgFlag, rest[1:])
	default:
		fmt.Fprintf(os.Stderr, "netvault: unknown command %q\n", rest[0])
		fs.Usage()
		return 2
	}
}

func loadConfig(cfgFlag string) (*config.Config, error) {
	path, err := config.Find(cfgFlag)
	if err != nil {
		return nil, err
	}
	return config.Load(path)
}

func cmdInit(cfgFlag string) int {
	cfg, err := loadConfig(cfgFlag)
	if err != nil {
		return fail(err)
	}
	if err := store.Init(cfg.DataRoot); err != nil {
		return fail(err)
	}
	if err := os.MkdirAll(cfg.LogDir, 0o750); err != nil {
		return fail(fmt.Errorf("create log_dir: %w", err))
	}
	fmt.Println("data directory ready:", cfg.DataRoot)
	fmt.Println("log directory ready: ", cfg.LogDir)
	return 0
}

func cmdCollect(cfgFlag string, args []string) int {
	fs := flag.NewFlagSet("collect", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	device := fs.String("device", "", "device name (required)")
	task := fs.String("task", "", "task name (required)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *device == "" || *task == "" {
		fmt.Fprintln(os.Stderr, "netvault collect: --device and --task are required")
		return 2
	}
	cfg, err := loadConfig(cfgFlag)
	if err != nil {
		return fail(err)
	}
	env, err := service.LoadEnv(cfg)
	if err != nil {
		return fail(err)
	}
	out, err := (&service.Collector{Env: env}).Collect(*device, *task)
	if out != nil {
		fmt.Print(out.Summary())
	}
	if err != nil {
		return fail(err)
	}
	if out.State != store.StateSucceeded {
		return 1
	}
	return 0
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "netvault:", err)
	return 1
}