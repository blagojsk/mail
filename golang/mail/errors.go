package mail

import (
	"errors"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// ErrInvalid is matched (errors.Is) by every construction refusal in this module: an address that
// is not local@domain, a control character in a header value, an ill-formed language tag, a blank
// required field, an unusable attachment, a subject with a line break.
//
// It is NOT an [ErrMail]. A malformed value is a bug in the calling code, discovered before
// anything was attempted, and it is a different thing from a mail that could not be delivered.
var ErrInvalid = check.ErrInvalid

// ErrMail is matched (errors.Is) by everything [Mailer.Send] returns on purpose: test for it to
// catch all of it. The three specific sentinels below each also match it.
var ErrMail = errors.New("mail: failure")

// Sentinels for the three specific failures, for errors.Is. Use errors.As with the matching type
// to read the details.
var (
	// ErrTemplateNotFound is matched by [TemplateNotFoundError].
	ErrTemplateNotFound = errors.New("mail: template not found")
	// ErrTemplateRendering is matched by [TemplateRenderingError].
	ErrTemplateRendering = errors.New("mail: template could not be rendered")
	// ErrTransport is matched by [TransportError].
	ErrTransport = errors.New("mail: transport failure")
)

// InvalidError is the refusal behind [ErrInvalid]: which field (Field), and why (Message).
type InvalidError = check.InvalidError

// Error is a [Mailer] failure that is none of the three specific kinds, such as one a consumer
// builds for [RecordingMailer.FailWith]. It matches [ErrMail].
type Error struct {
	msg   string
	cause error
}

// NewError builds a generic mail failure; cause may be nil.
func NewError(message string, cause error) *Error {
	return &Error{msg: message, cause: cause}
}

func (e *Error) Error() string { return e.msg }

// Unwrap returns the cause, if any.
func (e *Error) Unwrap() error { return e.cause }

// Is makes errors.Is(err, ErrMail) true.
func (e *Error) Is(target error) bool { return target == ErrMail }

// TemplateNotFoundError means the [TemplateCatalog] had nothing for this (TemplateID, Locale),
// after whatever fallback chain it applies.
//
// This library adds no fallback of its own. If a consumer wants "any language rather than
// nothing", that belongs in their Resolve, where the choice is visible and testable, not in a
// transport that would quietly send a message in a language the recipient did not ask for.
type TemplateNotFoundError struct {
	TemplateID string
	Locale     string
}

func (e *TemplateNotFoundError) Error() string {
	return "no template '" + e.TemplateID + "' for locale '" + e.Locale +
		"' — the catalogue resolved nothing, and this library adds no fallback"
}

// Is matches [ErrTemplateNotFound] and [ErrMail].
func (e *TemplateNotFoundError) Is(target error) bool {
	return target == ErrTemplateNotFound || target == ErrMail
}

// TemplateRenderingError means the template was found and could not be turned into a message: a
// placeholder had no variable, or a substituted value put a line break in the subject. Both are
// programming errors surfaced at send time.
type TemplateRenderingError struct {
	TemplateID string
	// VariableName is the placeholder that had no value; empty when the failure was not about one
	// variable.
	VariableName string
	msg          string
}

// NewTemplateRenderingError builds the error; variableName is "" when no single variable is to
// blame.
func NewTemplateRenderingError(templateID, variableName, message string) *TemplateRenderingError {
	return &TemplateRenderingError{TemplateID: templateID, VariableName: variableName, msg: message}
}

func (e *TemplateRenderingError) Error() string { return e.msg }

// Variable returns the placeholder that had no value, and whether the failure was about one.
func (e *TemplateRenderingError) Variable() (name string, ok bool) {
	return e.VariableName, e.VariableName != ""
}

// Is matches [ErrTemplateRendering] and [ErrMail].
func (e *TemplateRenderingError) Is(target error) bool {
	return target == ErrTemplateRendering || target == ErrMail
}

// TransportError means the message was rendered and the transport would not deliver it: a refused
// SMTP conversation, an unreachable host, an API answering 401 or 429.
//
// A template failure will fail again identically until code changes, while this one is often
// worth retrying and is frequently somebody else's outage; a caller that swallows mail failures
// but alerts on configuration mistakes keys off exactly this difference.
type TransportError struct {
	msg    string
	cause  error
	status int
}

// NewTransportError builds a transport failure with a cause and no HTTP status (SMTP, a network
// error).
func NewTransportError(message string, cause error) *TransportError {
	return &TransportError{msg: message, cause: cause}
}

// NewTransportStatusError builds a transport failure for an API that answered with an HTTP status.
func NewTransportStatusError(message string, statusCode int) *TransportError {
	return &TransportError{msg: message, status: statusCode}
}

func (e *TransportError) Error() string { return e.msg }

// Unwrap returns the cause, if any.
func (e *TransportError) Unwrap() error { return e.cause }

// StatusCode is the HTTP status the API answered with; ok is false for a transport that has none
// (SMTP).
func (e *TransportError) StatusCode() (code int, ok bool) {
	return e.status, e.status != 0
}

// Is matches [ErrTransport] and [ErrMail].
func (e *TransportError) Is(target error) bool {
	return target == ErrTransport || target == ErrMail
}
