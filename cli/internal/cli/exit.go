package cli

import "fmt"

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
