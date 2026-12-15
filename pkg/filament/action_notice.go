package filament

import "errors"

// ActionNoticeError is returned by an action's Handle that ran and wants
// to tell the user how it went in this run, for example "Moved 3 of 4; 1
// couldn't move." It is not a failure: whatever the action did is kept.
// The web panel goes back to the list as after any success and shows
// Message there once, as an info notice; the client API answers 200 with
// Message as the "message" (in place of the action's SuccessMessage).
type ActionNoticeError struct {
	Message string
}

func (e *ActionNoticeError) Error() string { return e.Message }

// ActionNotice returns what an action's Handle returns when it ran and
// has a message for this run in place of its static SuccessMessage. It
// may be wrapped.
func ActionNotice(message string) error {
	return &ActionNoticeError{Message: message}
}

// actionNotice reports whether err is an ActionNotice, with its message.
func actionNotice(err error) (string, bool) {
	var notice *ActionNoticeError
	if errors.As(err, &notice) {
		return notice.Message, true
	}
	return "", false
}
