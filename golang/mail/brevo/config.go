// Package brevo is the Brevo transactional email API transport: [Mailer] posts to /smtp/email over
// net/http.
package brevo

import (
	"net/url"
	"time"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// DefaultBaseURL is Brevo's production transactional email API.
const DefaultBaseURL = "https://api.brevo.com/v3"

// DefaultTimeout is the HTTP timeout when none is configured.
const DefaultTimeout = 10 * time.Second

// Config is what [Mailer] needs to reach Brevo's transactional email API: a credential, a sender
// identity, and where to send. It is immutable.
//
// The API key must never be logged. It is a bearer credential for Brevo's whole account, not a
// per-message token. Unlike the Java record, whose generated toString prints it, [Config.String]
// masks it, so a stray log line carrying the config does not leak it; do not rely on that.
//
// The base URL exists so a test can point at a local stub and so a consumer behind an outbound
// proxy can route through it. It is NOT a way to point this mailer at a different vendor: a
// different provider's API is a different wire shape, and [Mailer] writes Brevo's.
type Config struct {
	apiKey      string
	senderEmail string
	senderName  string
	replyTo     string
	baseURL     string
	timeout     time.Duration
}

// Option sets an optional field of a [Config].
type Option func(*Config)

// WithSenderName sets the sender.name every message is sent under unless the mail has its own
// sender; "" or a blank string means none (Brevo then shows the address alone).
func WithSenderName(name string) Option {
	return func(c *Config) { c.senderName = check.BlankToEmpty(name) }
}

// WithReplyTo sets the default Reply-To address, which a mail's own Reply-To overrides per message;
// a blank string means none.
func WithReplyTo(replyTo string) Option {
	return func(c *Config) { c.replyTo = check.BlankToEmpty(replyTo) }
}

// WithBaseURL sets the API root; "" means [DefaultBaseURL]. It must be an absolute URL.
func WithBaseURL(baseURL string) Option {
	return func(c *Config) { c.baseURL = baseURL }
}

// WithTimeout sets the HTTP connect and request timeout, which must be positive.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Config) { c.timeout = timeout }
}

// NewConfig builds a config from the two required values, apiKey (Brevo's api-key header value) and
// senderEmail (the sender.email every message is sent as), and any options. Every optional field
// otherwise takes its default. A refusal matches mail.ErrInvalid.
func NewConfig(apiKey, senderEmail string, options ...Option) (Config, error) {
	c := Config{baseURL: DefaultBaseURL, timeout: DefaultTimeout}
	for _, option := range options {
		option(&c)
	}
	var err error
	if c.apiKey, err = check.RequireText(apiKey, "apiKey"); err != nil {
		return Config{}, err
	}
	if c.senderEmail, err = check.RequireText(senderEmail, "senderEmail"); err != nil {
		return Config{}, err
	}
	if check.IsBlank(c.baseURL) {
		c.baseURL = DefaultBaseURL
	}
	if u, err := url.Parse(c.baseURL); err != nil || u.Scheme == "" || u.Host == "" {
		return Config{}, check.Invalid("baseUrl", "baseUrl must be an absolute URL, was: %s", c.baseURL)
	}
	if c.timeout <= 0 {
		return Config{}, check.Invalid("timeout", "timeout must be positive, was: %s", c.timeout)
	}
	return c, nil
}

// APIKey is Brevo's api-key header value.
func (c Config) APIKey() string { return c.apiKey }

// SenderEmail is the sender.email every message is sent as.
func (c Config) SenderEmail() string { return c.senderEmail }

// SenderName is the sender.name; "" for none.
func (c Config) SenderName() string { return c.senderName }

// ReplyTo is the default Reply-To address; "" for none.
func (c Config) ReplyTo() string { return c.replyTo }

// BaseURL is the API root.
func (c Config) BaseURL() string { return c.baseURL }

// Timeout is the HTTP connect and request timeout.
func (c Config) Timeout() time.Duration { return c.timeout }

// String formats the config for a log line with the API key masked.
func (c Config) String() string {
	return "brevo.Config[apiKey=****, senderEmail=" + c.senderEmail +
		", senderName=" + c.senderName +
		", replyTo=" + c.replyTo +
		", baseUrl=" + c.baseURL +
		", timeout=" + c.timeout.String() + "]"
}

// GoString keeps %#v from printing the API key.
func (c Config) GoString() string { return c.String() }
