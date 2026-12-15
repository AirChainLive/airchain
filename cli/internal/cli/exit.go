package cli

import (
	"errors"
	"fmt"
	"io"
)

// ExitError carries a desired process exit code out of a Cobra RunE.
// Convention:
//   - 0: success (no ExitError returned)
//   - 1: validation failure (invalid manifest, schema error)
//   - 2: command not implemented in this release
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

// NewExit builds an ExitError with a formatted message.
func NewExit(code int, format string, args ...any) *ExitError {
	return &ExitError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// Report writes the error a command returned to w and returns the
// process exit code for it: the code an ExitError carries, 1 for any
// other error and 0 for none. Every subcommand silences Cobra's own
// error line, so this is where a person sees why a command failed.
func Report(err error, w io.Writer) int {
	if err == nil {
		return 0
	}
	code := 1
	var ee *ExitError
	if errors.As(err, &ee) {
		code = ee.Code
	}
	if msg := err.Error(); msg != "" {
		fmt.Fprintln(w, "error:", msg)
	}
	return code
}
