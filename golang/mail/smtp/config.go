// Package smtp is the SMTP transport: [Mailer] sends over net/smtp, with STARTTLS and
// username/password authentication, and builds the MIME message itself.
//
// It lives in its own package, as Java's mail-smtp lives in its own artifact, so that a consumer who
// only ever calls an HTTP provider does not link an SMTP client.
package smtp

import (
	"crypto/tls"
	"strconv"
	"time"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// DefaultTimeout is the connect, read and write timeout when none is configured.
const DefaultTimeout = 10 * time.Second

// Config is connection details for one SMTP server: where to connect, how to authenticate (if at
// all), and what every message sent through it says it is from. It is immutable, and meant to be
// built once and handed to a single [Mailer].
//
// The password is never printed: [Config.String] masks both the username and the password, because
// this is exactly the kind of value that ends up interpolated into a log line by someone debugging
// a connection that will not connect.
type Config struct {
	host             string
	port             int
	username         string
	password         string
	from             string
	replyTo          string
	startTLS         bool
	startTLSRequired bool
	timeout          time.Duration
	tlsConfig        *tls.Config
}

// Option sets an optional field of a [Config].
type Option func(*Config)

// WithCredentials turns authentication on. A blank username means no authentication; a blank
// password normalises to none.
func WithCredentials(username, password string) Option {
	return func(c *Config) {
		c.username = check.BlankToEmpty(username)
		c.password = check.BlankToEmpty(password)
	}
}

// WithReplyTo sets the default Reply-To address. A message's own Reply-To is the more specific
// statement and overrides it. A blank string means none.
func WithReplyTo(replyTo string) Option {
	return func(c *Config) { c.replyTo = check.BlankToEmpty(replyTo) }
}

// WithStartTLS sets whether to request a STARTTLS upgrade at all. On its own this is
// opportunistic: a server that does not advertise the extension is still spoken to, in the clear.
// See [WithStartTLSRequired]. The default is true.
func WithStartTLS(startTLS bool) Option {
	return func(c *Config) { c.startTLS = startTLS }
}

// WithStartTLSRequired sets whether a server that does not offer STARTTLS is refused rather than
// spoken to in the clear; false keeps the opportunistic behaviour. The default is false, only so
// that adopting this library does not change what an existing deployment does.
//
// Recommended for any relay reached over a network you do not own, port 587 above all, where
// STARTTLS is how the conversation becomes private at all. It needs STARTTLS enabled: the pair
// "required but not enabled" is refused by [NewConfig].
func WithStartTLSRequired(required bool) Option {
	return func(c *Config) { c.startTLSRequired = required }
}

// WithTimeout sets the connect, read and write timeout, applied to all three (each read and each
// write gets that long). It must be positive. The default is [DefaultTimeout].
func WithTimeout(timeout time.Duration) Option {
	return func(c *Config) { c.timeout = timeout }
}

// WithTLSConfig sets the TLS configuration the STARTTLS upgrade uses, for a private certificate
// authority or a pinned certificate. ServerName defaults to the host and MinVersion to TLS 1.2. The
// default verifies the server's certificate chain and name against the system roots. This has no
// Java counterpart, where the JVM trust store is the only lever.
func WithTLSConfig(config *tls.Config) Option {
	return func(c *Config) { c.tlsConfig = config.Clone() }
}

// NewConfig builds a config for host:port that sends as from, on a 10-second timeout, with no
// authentication and STARTTLS attempted but not required.
//
// A refusal matches mail.ErrInvalid. Requiring STARTTLS without enabling it is one: requiring it
// while not enabling it would ask for a guarantee and send in the clear, the one shape of this pair
// a reader could mistake for transport security. Which of the two flags the caller meant is not this
// constructor's to guess.
func NewConfig(host string, port int, from string, options ...Option) (Config, error) {
	c := Config{port: port, startTLS: true, timeout: DefaultTimeout}
	for _, option := range options {
		option(&c)
	}
	var err error
	if c.host, err = check.RequireText(host, "host"); err != nil {
		return Config{}, err
	}
	if c.from, err = check.RequireText(from, "from"); err != nil {
		return Config{}, err
	}
	if port < 1 || port > 65535 {
		return Config{}, check.Invalid("port", "port must be between 1 and 65535, was: %d", port)
	}
	if c.startTLSRequired && !c.startTLS {
		return Config{}, check.Invalid("startTlsRequired",
			"startTlsRequired needs startTls: requiring STARTTLS while not enabling it would send in the clear")
	}
	if c.timeout <= 0 {
		return Config{}, check.Invalid("timeout", "timeout must be positive, was: %s", c.timeout)
	}
	return c, nil
}

// Host is the SMTP server's hostname or address.
func (c Config) Host() string { return c.host }

// Port is the SMTP server's port, 1-65535.
func (c Config) Port() int { return c.port }

// Username is the SMTP username; "" for no authentication.
func (c Config) Username() string { return c.username }

// Password is the SMTP password, paired with the username; "" for none. It is never printed.
func (c Config) Password() string { return c.password }

// From is the From address for every message this config sends, and the envelope sender of all of
// them. Required.
func (c Config) From() string { return c.from }

// ReplyTo is the default Reply-To address; "" for none.
func (c Config) ReplyTo() string { return c.replyTo }

// StartTLS reports whether a STARTTLS upgrade is requested at all.
func (c Config) StartTLS() bool { return c.startTLS }

// StartTLSRequired reports whether a server that does not offer STARTTLS is refused.
func (c Config) StartTLSRequired() bool { return c.startTLSRequired }

// Timeout is the connect, read and write timeout.
func (c Config) Timeout() time.Duration { return c.timeout }

// HasCredentials reports whether authentication is on.
func (c Config) HasCredentials() bool { return c.username != "" }

// String formats the config for a log line, with the username and password masked.
func (c Config) String() string {
	return "smtp.Config[host=" + c.host +
		", port=" + strconv.Itoa(c.port) +
		", username=" + mask(c.username) +
		", password=" + mask(c.password) +
		", from=" + c.from +
		", replyTo=" + c.replyTo +
		", startTls=" + strconv.FormatBool(c.startTLS) +
		", startTlsRequired=" + strconv.FormatBool(c.startTLSRequired) +
		", timeout=" + c.timeout.String() + "]"
}

func mask(value string) string {
	if value == "" {
		return "null"
	}
	return "****"
}

// GoString keeps %#v from printing the credentials.
func (c Config) GoString() string { return c.String() }
