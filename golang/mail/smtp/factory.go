package smtp

import (
	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/config"
)

// FromProperties builds an SMTP [Mailer] from the mail.* properties; it is a [config.SMTPFactory],
// and handing it to config.WithSMTP is what makes SMTP selectable. The properties are the config
// package's: one struct describing the whole namespace, so an operator never has to know which
// package reads which key.
//
// Credentials are optional: a relay reached over a private network often has none, and enabling SMTP
// AUTH against a server that does not offer it fails the send outright. So authentication is turned
// on by a non-blank Username alone.
func FromProperties(p config.Properties, renderer *mail.TemplateRenderer) (mail.Mailer, error) {
	options := []Option{
		WithStartTLS(p.StartTLS),
		WithStartTLSRequired(p.StartTLSRequired),
		WithTimeout(p.Timeout),
		WithReplyTo(p.ReplyTo),
	}
	if p.Username != "" {
		options = append(options, WithCredentials(p.Username, p.Password))
	}
	cfg, err := NewConfig(p.Host, p.Port, p.From, options...)
	if err != nil {
		return nil, err
	}
	return NewMailer(cfg, renderer)
}
