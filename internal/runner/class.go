// Package runner runs a task on a device and reports the result, with every
// failure sorted into a class that the retry rules can act on.
package runner

import (
	"errors"
	"io"
	"net"
	"strings"

	"netvault/internal/credentials"
	"netvault/internal/transport"
)

// FailureClass says why an attempt failed.
type FailureClass string

const (
	ClassNone        FailureClass = ""
	ClassUnreachable FailureClass = "unreachable"
	ClassAuth        FailureClass = "auth_failed"
	ClassAlgorithm   FailureClass = "algorithm_mismatch"
	ClassHostKey     FailureClass = "host_key_changed"
	ClassTimeout     FailureClass = "timeout"
	ClassEnable      FailureClass = "enable_failed"
	ClassConnection  FailureClass = "connection_lost"
	ClassIncomplete  FailureClass = "incomplete_output"
	ClassDevice      FailureClass = "device_error"
	ClassConfig      FailureClass = "config_error"
	ClassUnknown     FailureClass = "unknown"
)

// Retryable reports whether trying again can help. Authentication, host key,
// and enable failures are never retried: repeated bad logins can lock the
// account on the device, and a changed key needs a person to look at it.
func (c FailureClass) Retryable() bool {
	switch c {
	case ClassUnreachable, ClassTimeout, ClassConnection, ClassIncomplete, ClassUnknown:
		return true
	}
	return false
}

// Classify sorts an error into a failure class.
func Classify(err error) FailureClass {
	if err == nil {
		return ClassNone
	}
	switch {
	case errors.Is(err, transport.ErrHostKeyChanged):
		return ClassHostKey
	case errors.Is(err, transport.ErrEnableFailed):
		return ClassEnable
	case errors.Is(err, transport.ErrTimeout):
		return ClassTimeout
	case errors.Is(err, credentials.ErrNoCredential):
		return ClassConfig
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return ClassConnection
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "host key changed"):
		return ClassHostKey
	case strings.Contains(msg, "unable to authenticate"):
		return ClassAuth
	case strings.Contains(msg, "no common algorithm"):
		return ClassAlgorithm
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return ClassUnreachable
	}
	return ClassUnknown
}