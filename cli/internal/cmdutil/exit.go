package cmdutil

import "errors"

type exitError struct {
	error
	code int
}

func (e exitError) Unwrap() error { return e.error }

// WithExitCode makes the command end with this code when the error stops it, so that a script can tell why.
func WithExitCode(code int, err error) error {
	return exitError{error: err, code: code}
}

// ExitCode is the code to end with after an error: 1, unless the error has its own.
func ExitCode(err error) int {
	if coded, ok := errors.AsType[exitError](err); ok {
		return coded.code
	}
	return 1
}
