package mail

import "context"

// Mailer sends a [Mail]. The one thing a consumer depends on.
//
// # The failure contract
//
// Send returns an error. Every failure (an unknown template, a variable the template needs and the
// caller did not supply, an SMTP server that refused, an API that answered 401) arrives as an error
// matching [ErrMail]. Nothing is swallowed here.
//
// That is a deliberate inversion of what most callers actually want. A transactional mail usually
// accompanies a database write that has already succeeded, and failing the request because a mail
// server was briefly unreachable would undo real work for a notification. So most consumers will
// log and carry on, and they should. But a library that swallowed on their behalf would take the
// choice away from the one case where it matters: a mail that IS the mechanism rather than a
// notice (an email-change confirmation link, a password reset) has nothing left to do if it was not
// sent, and a caller that cannot tell will report success to a user who will never receive it.
// Returning the error puts the decision at the call site, which is the only place that knows which
// kind of mail this is.
//
// Implementations must not silently succeed. If a transport cannot report delivery failure,
// [LoggingMailer] genuinely does not send, and that is stated in its own documentation, loudly.
//
// The errors are [TemplateNotFoundError] if the catalogue has no template for the id and locale,
// [TemplateRenderingError] if a placeholder has no variable or the rendered subject is not a legal
// header value, and [TransportError] if the transport refused or could not be reached. A cancelled
// or expired ctx surfaces as a [TransportError] wrapping ctx.Err().
//
// Substitution is strict and happens at SEND time, before anything touches a network. See
// [TemplateRenderer].
//
// Implementations must be safe for concurrent use: build one and share it.
type Mailer interface {
	Send(ctx context.Context, mail Mail) error
}

// MailerFunc adapts a function to a [Mailer].
type MailerFunc func(ctx context.Context, mail Mail) error

// Send calls f.
func (f MailerFunc) Send(ctx context.Context, mail Mail) error { return f(ctx, mail) }
