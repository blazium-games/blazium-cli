package output

import (
	"errors"
	"strings"
)

// Semantic exit codes mapped from standardized Blazium error prefixes.
const (
	ExitOK                  = 0
	ExitError               = 1
	ExitValidation          = 2
	ExitNoInstance          = 3
	ExitDenied              = 4
	ExitTimeoutOrCancelled  = 5
	ExitOutcomeUnknown      = 6
	ExitUnsupportedHeadless = 7
)

// ExitErrorWithCode wraps an error with an explicit CLI exit code.
type ExitErrorWithCode struct {
	Code int
	Err  error
}

func (e *ExitErrorWithCode) Error() string {
	if e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *ExitErrorWithCode) Unwrap() error { return e.Err }

// ExitCodeForError returns the semantic exit code corresponding to err.
func ExitCodeForError(err error) int {
	if err == nil {
		return ExitOK
	}
	var coded *ExitErrorWithCode
	if errors.As(err, &coded) {
		return coded.Code
	}
	msg := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.HasPrefix(msg, "validation:"):
		return ExitValidation
	case strings.HasPrefix(msg, "no_instance:"),
		strings.HasPrefix(msg, "not_ready:"),
		strings.HasPrefix(msg, "no_game_session:"):
		return ExitNoInstance
	case strings.HasPrefix(msg, "denied:"):
		return ExitDenied
	case strings.HasPrefix(msg, "timeout:"),
		strings.HasPrefix(msg, "cancelled:"):
		return ExitTimeoutOrCancelled
	case strings.HasPrefix(msg, "outcome_unknown:"):
		return ExitOutcomeUnknown
	case strings.HasPrefix(msg, "unsupported_headless:"):
		return ExitUnsupportedHeadless
	default:
		return ExitError
	}
}
