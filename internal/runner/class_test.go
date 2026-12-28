package runner

import (
	"errors"
	"fmt"
	"io"
	"net"
	"testing"

	"netvault/internal/credentials"
	"netvault/internal/transport"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want FailureClass
	}{
		{"none", nil, ClassNone},
		{"host key", fmt.Errorf("ssh to x: ssh: handshake failed: %w", transport.ErrHostKeyChanged), ClassHostKey},
		{"enable", fmt.Errorf("login: %w", transport.ErrEnableFailed), ClassEnable},
		{"timeout", fmt.Errorf("run: %w", transport.ErrTimeout), ClassTimeout},
		{"no credential", fmt.Errorf("brand: %w", credentials.ErrNoCredential), ClassConfig},
		{"auth", errors.New("ssh: handshake failed: ssh: unable to authenticate, attempted methods [none password], no supported methods remain"), ClassAuth},
		{"algorithm", errors.New("ssh: handshake failed: ssh: no common algorithm for key exchange; client offered: [a], server offered: [b]"), ClassAlgorithm},
		{"refused", fmt.Errorf("dial x: %w", &net.OpError{Op: "dial", Err: errors.New("connection refused")}), ClassUnreachable},
		{"eof", fmt.Errorf("read: %w", io.ErrUnexpectedEOF), ClassConnection},
		{"other", errors.New("something odd"), ClassUnknown},
	}
	for _, c := range cases {
		if got := Classify(c.err); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRetryable(t *testing.T) {
	retry := []FailureClass{ClassUnreachable, ClassTimeout, ClassConnection, ClassIncomplete, ClassUnknown}
	never := []FailureClass{ClassNone, ClassAuth, ClassHostKey, ClassEnable, ClassConfig, ClassAlgorithm, ClassDevice}
	for _, c := range retry {
		if !c.Retryable() {
			t.Errorf("%q should be retryable", c)
		}
	}
	for _, c := range never {
		if c.Retryable() {
			t.Errorf("%q must not be retried", c)
		}
	}
}