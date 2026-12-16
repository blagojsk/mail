package config

import (
	"log/slog"
	"strconv"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/brevo"
	"github.com/blagojsk/mail/golang/mail/internal/check"
	"github.com/blagojsk/mail/golang/mail/resend"
)

// ErrBothProviders is returned when both mail.brevo.api-key and mail.resend.api-key are set. The two
// HTTP providers are equal in precedence with no rule between them, so picking one silently would be
// a coin flip dressed up as a feature: configuring both is a refusal, not a precedence rule. It also
// matches mail.ErrInvalid.
var ErrBothProviders = &bothProvidersError{}

type bothProvidersError struct{}

func (*bothProvidersError) Error() string {
	return "Both mail.brevo.api-key and mail.resend.api-key are set. Configure exactly one HTTP mail provider."
}

func (*bothProvidersError) Is(target error) bool { return target == mail.ErrInvalid }

// SMTPFactory builds the SMTP mailer from the properties. mail/smtp provides one
// (smtp.FromProperties); passing it to [WithSMTP] is the Go spelling of having the mail-smtp
// artifact on the classpath.
type SMTPFactory func(p Properties, renderer *mail.TemplateRenderer) (mail.Mailer, error)

// Option configures [NewMailer].
type Option func(*selection)

type selection struct {
	smtp   SMTPFactory
	logger *slog.Logger
}

// WithSMTP makes SMTP selectable. Without it, MAIL_HOST names a transport this build cannot reach,
// and the selection falls through (see [NewMailer]), exactly as a Java application without the
// mail-smtp jar does.
func WithSMTP(factory SMTPFactory) Option {
	return func(s *selection) { s.smtp = factory }
}

// WithLogger sets where the selection reports what it chose, and what is missing when it chose to
// log instead of send. The default is slog.Default().
func WithLogger(logger *slog.Logger) Option {
	return func(s *selection) { s.logger = logger }
}

// NewMailer builds exactly one [mail.Mailer], chosen by what is configured. Order of preference,
// highest first (a Mailer the consumer built themselves is simply used instead of calling this):
//
//  1. SMTP, if Host and From are set AND [WithSMTP] was given. SMTP outranks both HTTP providers,
//     so a deployment that also set an API key is answered before the next check runs.
//  2. A refusal, [ErrBothProviders], if both HTTP API keys are set, judged on the keys alone.
//  3. Brevo, if its API key and From are set.
//  4. Resend, if its API key and From are set.
//  5. [mail.LoggingMailer]: nothing usable is configured, and the application boots anyway.
//
// That last step is the inversion this library exists to make available: an application should start
// on a laptop, in a demo, and in a fresh clone with no mail account at all. It is the opposite of
// how a load-bearing dependency (an object store holding every image, say) should behave, and the
// difference is that a missing image breaks a page while a missing mail server costs a notice.
//
// The ways of arriving at the logging mailer are not equally intentional, and only one of them is
// fine. Each is said at WARN, naming what is missing, because every one of them ends with mail that
// silently does not arrive.
//
// The renderer is required: this library ships no wording at all, so a mailer without a catalogue
// could not send anything. A nil renderer is refused, matching mail.ErrInvalid.
func NewMailer(p Properties, renderer *mail.TemplateRenderer, options ...Option) (mail.Mailer, error) {
	if renderer == nil {
		return nil, check.Invalid("renderer", "renderer must not be nil: without a TemplateCatalog there is no Mailer")
	}
	s := selection{logger: slog.Default()}
	for _, option := range options {
		option(&s)
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}

	if p.SMTPConfigured() && s.smtp != nil {
		mailer, err := s.smtp(p, renderer)
		if err != nil {
			return nil, err
		}
		s.logger.Info("Mail configured: SMTP " + p.Host + ":" + strconv.Itoa(p.Port) + " as " + p.From)
		return mailer, nil
	}
	// Checked on the keys alone, before From enters into anything.
	if p.BothHTTPAPIKeysConfigured() {
		return nil, ErrBothProviders
	}
	if p.BrevoConfigured() {
		cfg, err := p.BrevoConfig()
		if err != nil {
			return nil, err
		}
		mailer, err := brevo.NewMailer(cfg, renderer)
		if err != nil {
			return nil, err
		}
		s.logger.Info("Mail configured: Brevo API at " + cfg.BaseURL() + ", sending as " + p.From)
		return mailer, nil
	}
	if p.ResendConfigured() {
		cfg, err := p.ResendConfig()
		if err != nil {
			return nil, err
		}
		mailer, err := resend.NewMailer(cfg, renderer)
		if err != nil {
			return nil, err
		}
		s.logger.Info("Mail configured: Resend API at " + cfg.BaseURL() + ", sending as " + p.From)
		return mailer, nil
	}
	warnAboutWhatIsMissing(p, s.logger)
	return mail.NewLoggingMailer(renderer, s.logger)
}

// The warnings, verbatim in their naming of what to set.
const (
	warnFromMissing = "A mail transport is configured but `mail.from` is not, so nothing will be sent — " +
		"every message will be logged instead. Set MAIL_FROM to the address messages should come from."
	warnNoSMTP = "`mail.host` is set but no SMTP mailer was created, so every message will be logged " +
		"instead of sent. Add the mail/smtp package to the build and pass smtp.FromProperties to " +
		"config.WithSMTP — SMTP lives in its own package."
	warnNothing = "Mail is not configured — every message will be logged at WARN instead of sent. " +
		"Set MAIL_HOST (with mail/smtp wired in) or MAIL_BREVO_API_KEY or MAIL_RESEND_API_KEY, plus " +
		"MAIL_FROM, to send for real."
)

func warnAboutWhatIsMissing(p Properties, logger *slog.Logger) {
	switch {
	case p.FromMissing():
		logger.Warn(warnFromMissing)
	case p.SMTPConfigured():
		logger.Warn(warnNoSMTP)
	default:
		logger.Warn(warnNothing)
	}
}
