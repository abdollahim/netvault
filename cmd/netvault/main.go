// Command netvault archives device command output and tracks changes.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"netvault/internal/config"
	"netvault/internal/store"
)

// version is set at build time: go build -ldflags "-X main.version=0.5.0".
var version = "0.0.0-dev"

const usage = `netvault: scheduled SSH collection and change tracking for network devices

Usage:
  netvault [--config FILE] <command>

Commands:
  init      prepare the data directory and the log directory
  version   print the version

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
	default:
		fmt.Fprintf(os.Stderr, "netvault: unknown command %q\n", rest[0])
		fs.Usage()
		return 2
	}
}

func cmdInit(cfgFlag string) int {
	path, err := config.Find(cfgFlag)
	if err != nil {
		return fail(err)
	}
	cfg, err := config.Load(path)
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

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "netvault:", err)
	return 1
}