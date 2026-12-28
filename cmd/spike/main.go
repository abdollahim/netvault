// Command spike is a throwaway tool. It runs one command on one device in an
// interactive shell and reports output size, completeness, and timing.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"netvault/internal/credentials"
	"netvault/internal/profile"
	"netvault/internal/transport"
)

func main() {
	addr := flag.String("addr", "", "device address host:port (required)")
	cmd := flag.String("cmd", "show running-config", "command to run")
	pin := flag.String("pin", "", "host key pin file, kept outside the repo (required)")
	profPath := flag.String("profile", "profiles/cisco-ios.yaml", "brand profile file")
	credsPath := flag.String("creds", "config/credentials.yaml", "credentials file")
	flag.Parse()

	if *addr == "" || *pin == "" {
		fail("-addr and -pin are required")
	}

	prof, err := profile.LoadProfile(*profPath)
	if err != nil {
		fail(err.Error())
	}
	store, err := credentials.Load(*credsPath)
	if err != nil {
		fail(err.Error())
	}
	cred, err := store.Get(prof.Name)
	if err != nil {
		fail(err.Error())
	}

	client, err := transport.Dial(*addr,
		transport.ClientConfigFromProfile(prof, cred.Username, cred.Password, transport.PinnedHostKey(*pin)))
	if err != nil {
		fail(err.Error())
	}
	defer client.Close()

	start := time.Now()
	out, err := runInShell(client, prof, cred, *cmd)
	if err != nil {
		fail(err.Error())
	}
	os.Stdout.WriteString(out)

	complete := "n/a"
	if strings.Contains(*cmd, "running-config") {
		complete = fmt.Sprint(transport.LooksComplete(out))
	}
	fmt.Fprintf(os.Stderr, "\nbytes=%d complete=%s elapsed=%s\n",
		len(out), complete, time.Since(start).Round(time.Millisecond))
}

// runInShell logs in to the interactive shell, raises privilege when the
// login lands at the user-exec prompt, runs the profile's setup commands,
// and runs the command.
func runInShell(client *ssh.Client, prof *profile.Profile, cred credentials.Credential, cmd string) (string, error) {
	sh, err := transport.OpenShell(client, prof)
	if err != nil {
		return "", err
	}
	defer sh.Close()

	prompt, err := sh.Sync(prof.PromptTimeout())
	if err != nil {
		return "", fmt.Errorf("login prompt: %w", err)
	}
	if strings.HasSuffix(prompt, ">") {
		if cred.EnablePassword == "" {
			return "", fmt.Errorf("device needs enable mode but brand %q has no enable_password", prof.Name)
		}
		if err := sh.Enable(cred.EnablePassword, prof.PromptTimeout()); err != nil {
			return "", err
		}
	}
	for _, setup := range prof.Setup {
		if _, err := sh.Run(setup, prof.PromptTimeout()); err != nil {
			return "", fmt.Errorf("setup %q: %w", setup, err)
		}
	}
	return sh.Run(cmd, prof.CommandTimeout())
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "spike:", msg)
	os.Exit(1)
}