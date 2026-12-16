package mail

import (
	"context"
	"log/slog"
)

// LoggingMailer sends nothing. It renders each message and logs it at WARN instead.
//
// This is what an application with no mail configuration gets, and the reason it can boot at all: a
// fresh clone, a demo deployment or a laptop should be usable without an SMTP account or an API key,
// because a transactional mail, unlike, say, the object store an image-heavy product cannot function
// without, is a notice rather than a load-bearing part of most flows.
//
// WARN, not INFO, deliberately. This type is a silent failure wearing a disguise: every send
// succeeds and no mail arrives. The log level is the only thing standing between that and an
// operator who believes mail works. It is also, locally, a feature: a mail whose whole content is a
// confirmation link is readable straight out of the log, which is how a developer completes an
// email change with no mail server at all.
//
// The text body is what reaches the log, never the HTML alternative: the two say the same thing by
// construction, and markup in a log line is noise a developer reading a confirmation link has to
// scroll past.
type LoggingMailer struct {
	renderer *TemplateRenderer
	logger   *slog.Logger
}

// NewLoggingMailer builds a mailer that logs through logger, or through slog.Default() when logger
// is nil.
func NewLoggingMailer(renderer *TemplateRenderer, logger *slog.Logger) (*LoggingMailer, error) {
	if renderer == nil {
		return nil, invalidNil("renderer")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &LoggingMailer{renderer: renderer, logger: logger}, nil
}

// Send renders first, and lets a rendering failure travel. Not sending is one thing; hiding a
// template that names a variable nobody supplies is another, and a deployment that is unconfigured
// today will be configured tomorrow with that bug still in it.
func (m *LoggingMailer) Send(ctx context.Context, mail Mail) error {
	rendered, err := m.renderer.Render(mail)
	if err != nil {
		return err
	}
	reply := ""
	if rendered.HasReplyTo() {
		reply = " (reply-to " + rendered.ReplyTo() + ")"
	}
	m.logger.WarnContext(ctx, "Mail is not configured — would have sent to "+rendered.Recipient()+
		reply+": ["+rendered.Subject()+"]\n"+rendered.Body())
	return nil
}
