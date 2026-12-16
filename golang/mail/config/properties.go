// Package config is the Go counterpart of the Java library's optional Spring Boot
// autoconfiguration: the mail.* properties (as MAIL_* environment variables) in one struct, and the
// choice of which [mail.Mailer] they select.
//
// Everything here is optional. A consumer that builds its transport by hand never imports this
// package, and this package never imports the SMTP transport: mail/smtp offers a factory the
// consumer hands in, the way the Java artifact's autoconfiguration is registered only when its jar
// is on the classpath.
package config

import (
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/blagojsk/mail/golang/mail/brevo"
	"github.com/blagojsk/mail/golang/mail/internal/check"
	"github.com/blagojsk/mail/golang/mail/resend"
)

// Properties is the whole mail.* namespace, in one struct.
//
// Including the SMTP keys, which nothing in the core packages reads (mail/smtp's factory does).
// Splitting them across the packages would be tidier internally and worse for the only person who
// matters here: an operator setting environment variables should not have to know which package
// owns which key.
//
// Every value defaults to blank or to a working default ([DefaultProperties]), so an application
// with no mail configuration at all still builds a mailer and boots.
type Properties struct {
	// From is the From address on every message (MAIL_FROM). No default: an address is a product's,
	// and a library inventing one would send mail from a domain it does not control. Its absence is
	// also what makes a half-configured deployment detectable, see [Properties.FromMissing].
	From string
	// ReplyTo is an optional Reply-To added to every message (MAIL_REPLY_TO). From is often a
	// noreply address, and a recipient who hits reply has to land somewhere read. A message's own
	// Reply-To overrides this.
	ReplyTo string
	// Host is the SMTP host (MAIL_HOST). Its presence is what selects the SMTP mailer.
	Host string
	// Port is the SMTP port (MAIL_PORT).
	Port int
	// Username is the SMTP username (MAIL_USERNAME); blank for no authentication.
	Username string
	// Password is the SMTP password (MAIL_PASSWORD).
	Password string
	// StartTLS is whether to attempt a STARTTLS upgrade at all (MAIL_START_TLS). On its own this is
	// opportunistic: a server that does not advertise the extension is still spoken to, in the clear.
	StartTLS bool
	// StartTLSRequired is whether a server that does not offer STARTTLS is refused instead
	// (MAIL_START_TLS_REQUIRED). Off by default, because turning it on changes what an existing
	// deployment does, but it is the setting a relay on port 587 should have.
	StartTLSRequired bool
	// Timeout is the connect and read timeout for whichever transport is selected (MAIL_TIMEOUT).
	Timeout time.Duration
	// Brevo is mail.brevo.*, the HTTP API alternative to SMTP.
	Brevo Provider
	// Resend is mail.resend.*, the other HTTP API alternative to SMTP.
	Resend Provider
}

// Provider is one HTTP API provider's keys.
type Provider struct {
	// APIKey's presence selects the provider's mailer. Never logged.
	APIKey string
	// SenderName is the display name beside the From address; blank for none.
	SenderName string
	// BaseURL is overridable for a test server or an outbound proxy, not for another vendor; blank
	// means the provider's production API.
	BaseURL string
}

// DefaultProperties is what an environment with nothing set binds to: port 587, STARTTLS attempted
// but not required, a ten-second timeout, and the providers' production base URLs.
func DefaultProperties() Properties {
	return Properties{
		Port:     587,
		StartTLS: true,
		Timeout:  10 * time.Second,
		Brevo:    Provider{BaseURL: brevo.DefaultBaseURL},
		Resend:   Provider{BaseURL: resend.DefaultBaseURL},
	}
}

// The environment variable behind each property.
const (
	EnvFrom             = "MAIL_FROM"
	EnvReplyTo          = "MAIL_REPLY_TO"
	EnvHost             = "MAIL_HOST"
	EnvPort             = "MAIL_PORT"
	EnvUsername         = "MAIL_USERNAME"
	EnvPassword         = "MAIL_PASSWORD"
	EnvStartTLS         = "MAIL_START_TLS"
	EnvStartTLSRequired = "MAIL_START_TLS_REQUIRED"
	EnvTimeout          = "MAIL_TIMEOUT"
	EnvBrevoAPIKey      = "MAIL_BREVO_API_KEY"
	EnvBrevoSenderName  = "MAIL_BREVO_SENDER_NAME"
	EnvBrevoBaseURL     = "MAIL_BREVO_BASE_URL"
	EnvResendAPIKey     = "MAIL_RESEND_API_KEY"
	EnvResendSenderName = "MAIL_RESEND_SENDER_NAME"
	EnvResendBaseURL    = "MAIL_RESEND_BASE_URL"
)

// FromEnvironment binds the MAIL_* variables of the process environment.
func FromEnvironment() (Properties, error) {
	return FromLookup(os.LookupEnv)
}

// FromLookup binds the MAIL_* variables through lookup, which is os.LookupEnv for the real thing.
//
// A variable that is set but empty counts as unset and keeps its default. That is the reading that
// matches what an operator means: a deployment writes MAIL_HOST=${MAIL_HOST:-} as a matter of
// course, and "present and empty" must not mean "configured". A value that cannot be read (a port
// that is not a number, a boolean that is not one) is refused, matching mail.ErrInvalid, rather than
// guessed at.
//
// MAIL_TIMEOUT is a Go duration ("10s", "500ms"); a bare integer is read as milliseconds,
// and one too large for int64 nanoseconds is refused.
func FromLookup(lookup func(string) (string, bool)) (Properties, error) {
	p := DefaultProperties()
	text := func(name string, into *string) {
		if value, ok := lookup(name); ok && !check.IsBlank(value) {
			*into = strings.TrimSpace(value)
		}
	}
	text(EnvFrom, &p.From)
	text(EnvReplyTo, &p.ReplyTo)
	text(EnvHost, &p.Host)
	text(EnvUsername, &p.Username)
	text(EnvPassword, &p.Password)
	text(EnvBrevoAPIKey, &p.Brevo.APIKey)
	text(EnvBrevoSenderName, &p.Brevo.SenderName)
	text(EnvBrevoBaseURL, &p.Brevo.BaseURL)
	text(EnvResendAPIKey, &p.Resend.APIKey)
	text(EnvResendSenderName, &p.Resend.SenderName)
	text(EnvResendBaseURL, &p.Resend.BaseURL)

	if value, ok := lookup(EnvPort); ok && !check.IsBlank(value) {
		port, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return Properties{}, check.Invalid(EnvPort, "%s must be a number, was: %s", EnvPort, value)
		}
		p.Port = port
	}
	for _, flag := range []struct {
		name string
		into *bool
	}{{EnvStartTLS, &p.StartTLS}, {EnvStartTLSRequired, &p.StartTLSRequired}} {
		if value, ok := lookup(flag.name); ok && !check.IsBlank(value) {
			parsed, err := strconv.ParseBool(strings.TrimSpace(value))
			if err != nil {
				return Properties{}, check.Invalid(flag.name, "%s must be true or false, was: %s", flag.name, value)
			}
			*flag.into = parsed
		}
	}
	if value, ok := lookup(EnvTimeout); ok && !check.IsBlank(value) {
		timeout, err := parseTimeout(strings.TrimSpace(value))
		if err != nil {
			return Properties{}, check.Invalid(EnvTimeout, "%s must be a duration such as 10s or 500ms, was: %s", EnvTimeout, value)
		}
		p.Timeout = timeout
	}
	return p, nil
}

func parseTimeout(value string) (time.Duration, error) {
	if millis, err := strconv.ParseInt(value, 10, 64); err == nil {
		if millis > math.MaxInt64/int64(time.Millisecond) || millis < math.MinInt64/int64(time.Millisecond) {
			return 0, strconv.ErrRange
		}
		return time.Duration(millis) * time.Millisecond, nil
	}
	return time.ParseDuration(value)
}

// SMTPConfigured reports whether SMTP is fully usable. The host alone is not enough: a deployment
// that set MAIL_HOST and forgot MAIL_FROM would otherwise build a mailer that fails on its first
// real message rather than at boot, which is strictly worse than not configuring one.
func (p Properties) SMTPConfigured() bool {
	return !check.IsBlank(p.Host) && !check.IsBlank(p.From)
}

// BrevoConfigured is the same rule for Brevo: an API key with nothing to send from is not a
// configuration.
func (p Properties) BrevoConfigured() bool {
	return !check.IsBlank(p.Brevo.APIKey) && !check.IsBlank(p.From)
}

// ResendConfigured is the same rule for Resend.
func (p Properties) ResendConfigured() bool {
	return !check.IsBlank(p.Resend.APIKey) && !check.IsBlank(p.From)
}

// BothHTTPAPIKeysConfigured reports whether both HTTP providers were given a key, judged on the keys
// ALONE, deliberately not on From. "Which provider did you mean" is a question a deployment answers
// wrong the moment it sets both keys, whether or not it also got around to naming a From address;
// requiring From here as well would let a two-key, no-from deployment slip past this check and land
// on the ordinary "nothing configured" fallback instead of the refusal it should get. [NewMailer]
// refuses on this rather than picking one silently.
func (p Properties) BothHTTPAPIKeysConfigured() bool {
	return !check.IsBlank(p.Brevo.APIKey) && !check.IsBlank(p.Resend.APIKey)
}

// FromMissing reports that a transport was named and From was not: the one misconfiguration that
// would otherwise look exactly like "mail is deliberately unconfigured". [NewMailer] says so out
// loud rather than falling back in silence.
func (p Properties) FromMissing() bool {
	return check.IsBlank(p.From) &&
		(!check.IsBlank(p.Host) || !check.IsBlank(p.Brevo.APIKey) || !check.IsBlank(p.Resend.APIKey))
}

// BrevoConfig builds the Brevo transport's config from these properties; the shared ReplyTo and
// Timeout apply to it.
func (p Properties) BrevoConfig() (brevo.Config, error) {
	return brevo.NewConfig(p.Brevo.APIKey, p.From,
		brevo.WithSenderName(p.Brevo.SenderName),
		brevo.WithReplyTo(p.ReplyTo),
		brevo.WithBaseURL(p.Brevo.BaseURL),
		brevo.WithTimeout(p.Timeout))
}

// ResendConfig builds the Resend transport's config from these properties; the shared ReplyTo and
// Timeout apply to it.
func (p Properties) ResendConfig() (resend.Config, error) {
	return resend.NewConfig(p.Resend.APIKey, p.From,
		resend.WithSenderName(p.Resend.SenderName),
		resend.WithReplyTo(p.ReplyTo),
		resend.WithBaseURL(p.Resend.BaseURL),
		resend.WithTimeout(p.Timeout))
}
