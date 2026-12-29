// Package testdev provides an in-process SSH device for tests. It offers only
// legacy algorithms and behaves like a switch command line.
package testdev

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Options controls how the fake device behaves. Empty fields get defaults.
type Options struct {
	Hostname     string // default "sw1"
	User         string // default "ro"
	Password     string // default "secret"
	EnableSecret string // default "enablesecret"
	// Outputs maps a command to the text the device prints for it.
	Outputs map[string]string
}

func (o Options) withDefaults() Options {
	if o.Hostname == "" {
		o.Hostname = "sw1"
	}
	if o.User == "" {
		o.User = "ro"
	}
	if o.Password == "" {
		o.Password = "secret"
	}
	if o.EnableSecret == "" {
		o.EnableSecret = "enablesecret"
	}
	return o
}

// Start runs the device on a free local port and returns its host and port.
func Start(t *testing.T, o Options) (string, int) {
	t.Helper()
	o = o.withDefaults()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if c.User() == o.User && string(pw) == o.Password {
				return nil, nil
			}
			return nil, fmt.Errorf("access denied")
		},
		Config: ssh.Config{
			KeyExchanges: []string{"diffie-hellman-group14-sha1", "diffie-hellman-group1-sha1"},
			Ciphers:      []string{"aes128-cbc", "aes192-cbc", "aes256-cbc", "3des-cbc"},
			MACs:         []string{"hmac-sha1"},
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(nc, cfg, o)
		}
	}()
	return "127.0.0.1", ln.Addr().(*net.TCPAddr).Port
}

func serve(nc net.Conn, cfg *ssh.ServerConfig, o Options) {
	conn, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		nc.Close()
		return
	}
	defer conn.Close()
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		if nch.ChannelType() != "session" {
			nch.Reject(ssh.UnknownChannelType, "unsupported")
			continue
		}
		ch, creqs, err := nch.Accept()
		if err != nil {
			return
		}
		go handle(ch, creqs, o)
	}
}

// handle behaves like a switch terminal: silent until a newline arrives, then
// a prompt after each command.
func handle(ch ssh.Channel, reqs <-chan *ssh.Request, o Options) {
	defer ch.Close()
	go func() {
		for r := range reqs {
			r.Reply(r.Type == "pty-req" || r.Type == "shell", nil)
		}
	}()

	keys := make(chan byte, 4096)
	go func() {
		defer close(keys)
		b := make([]byte, 256)
		for {
			n, err := ch.Read(b)
			for _, c := range b[:n] {
				keys <- c
			}
			if err != nil {
				return
			}
		}
	}()

	prompt := o.Hostname + ">"
	say := func(s string) { io.WriteString(ch, s) }
	for {
		line, ok := readLine(keys)
		if !ok {
			return
		}
		switch {
		case line == "" || strings.HasPrefix(line, "terminal "):
			say(prompt)
		case line == "enable":
			say("Password: ")
			pw, ok := readLine(keys)
			if !ok {
				return
			}
			if pw == o.EnableSecret {
				prompt = o.Hostname + "#"
				say("\r\n" + prompt)
			} else {
				say("\r\n% Access denied\r\n" + prompt)
			}
		case line == "exit":
			return
		default:
			if out, ok := o.Outputs[line]; ok {
				say(strings.ReplaceAll(out, "\n", "\r\n"))
			} else {
				say("% Invalid input detected at '^' marker.\r\n")
			}
			say(prompt)
		}
	}
}

func readLine(keys <-chan byte) (string, bool) {
	var b strings.Builder
	for {
		c, ok := <-keys
		if !ok {
			return "", false
		}
		if c == '\n' {
			return strings.TrimRight(b.String(), "\r"), true
		}
		b.WriteByte(c)
	}
}