// Package mail is the contract of a small transactional-mail library shared by products that have
// nothing else in common.
//
// A message is a recipient address, an IETF language tag, a template id and a map of
// already-formatted strings (see [Mail]); the consumer's own [TemplateCatalog] turns that into
// text, [TemplateRenderer] substitutes it, and a [Mailer] sends it. No domain type ever appears in
// a signature here, and no product wording (a subject, a greeting, a default From address, a
// language name) lives in this module: every character a recipient reads comes from the
// consumer's catalogue. There is no locale fallback either; a catalogue that resolves nothing is a
// [TemplateNotFoundError].
//
// The sub-packages hold what talks to something: mail/brevo and mail/resend (HTTP APIs), mail/smtp
// (SMTP over net/smtp) and mail/config (the MAIL_* environment and the choice of transport).
// [LoggingMailer] and [RecordingMailer] sit here beside the contract because they need nothing but
// it.
//
// Construction refuses invalid input eagerly: a constructor returns an error matching
// [ErrInvalid], and that is a bug in the caller, raised before anything was attempted. What
// [Mailer.Send] returns matches [ErrMail] and is one of [TemplateNotFoundError],
// [TemplateRenderingError] or [TransportError]; nothing is swallowed.
//
// The module has no third-party dependency at runtime. Its go.mod requires go-smtp and go-sasl
// (both MIT), which only the tests import.
package mail
