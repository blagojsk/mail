package smtp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	netmail "net/mail"
	netsmtp "net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// Mailer sends mail over SMTP, speaking the protocol with net/smtp and writing the MIME message
// itself.
//
// It is safe for concurrent use: build one and share it, exactly as [mail.Mailer] requires of every
// implementation. Each Send opens its own connection (nothing about a connection is shared), so a
// slow relay holds up one message, not the others.
//
// It holds the rest of the [mail.Mailer] contract too: a template is rendered before anything
// touches the network, so a broken template never opens a socket, and every failure, rendering or
// transport, leaves this type as an error, never a silent no-op.
//
// # TLS and authentication
//
// With STARTTLS enabled ([Config.StartTLS]) the connection is upgraded when the server advertises
// the extension; on its own that is a preference, and a server that does not advertise it is spoken
// to in the clear. [Config.StartTLSRequired] is the promise: the send then fails rather than speak in
// the clear. Credentials, when configured, are sent after the upgrade with the mechanism the server
// offers, LOGIN preferred, then PLAIN. They are sent whatever the connection's state, so without
// StartTLSRequired a server that strips STARTTLS also receives the password in the clear, which is
// why the README recommends requiring it for any relay on port 587.
type Mailer struct {
	config   Config
	renderer *mail.TemplateRenderer
	tls      *tls.Config
	now      func() time.Time
}

// NewMailer builds a mailer for the server in config.
func NewMailer(config Config, renderer *mail.TemplateRenderer) (*Mailer, error) {
	if config.host == "" {
		return nil, check.Invalid("config", "config must not be the zero value; use NewConfig")
	}
	if renderer == nil {
		return nil, check.Invalid("renderer", "renderer must not be nil")
	}
	return &Mailer{config: config, renderer: renderer, tls: tlsConfigFor(config), now: time.Now}, nil
}

// Send renders the mail and sends it.
//
// It returns [mail.TemplateNotFoundError] if the catalogue has no template for the id and locale,
// [mail.TemplateRenderingError] if a placeholder has no variable or the rendered subject is not a
// legal header value, and [mail.TransportError] if the server refused the message, could not be
// reached or ctx ended; the message never contains the password.
//
// The From header is the mail's own sender when it has one and the config's From otherwise, while
// the envelope sender is always the config's, so bounces return to the relay's own address.
func (m *Mailer) Send(ctx context.Context, msg mail.Mail) error {
	rendered, err := m.renderer.Render(msg)
	if err != nil {
		return err
	}
	if err := m.deliver(ctx, rendered); err != nil {
		return mail.NewTransportError(
			"failed to send mail to "+rendered.Recipient()+" via "+m.config.host+":"+strconv.Itoa(m.config.port), err)
	}
	return nil
}

func (m *Mailer) deliver(ctx context.Context, rendered mail.RenderedMail) error {
	data, err := m.build(rendered, m.now())
	if err != nil {
		return err
	}
	envelopeFrom := m.config.from
	if address, err := netmail.ParseAddress(envelopeFrom); err == nil {
		envelopeFrom = address.Address
	}
	recipient, err := netmail.ParseAddress(rendered.Recipient())
	if err != nil {
		return fmt.Errorf("recipient: %w", err)
	}

	client, closeConn, err := m.connect(ctx)
	if err != nil {
		return err
	}
	defer closeConn()
	if err := m.converse(client, envelopeFrom, recipient.Address, data); err != nil {
		if ctx.Err() != nil {
			// The connection was closed under it because the caller gave up; say so, and keep the
			// protocol error as well.
			return errors.Join(ctx.Err(), err)
		}
		return err
	}
	return nil
}

// connect dials and reads the greeting. The returned func closes the connection and also stops
// watching ctx.
func (m *Mailer) connect(ctx context.Context) (*netsmtp.Client, func(), error) {
	address := net.JoinHostPort(m.config.host, strconv.Itoa(m.config.port))
	dialer := net.Dialer{Timeout: m.config.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, nil, err
	}
	// Abandoning the exchange when the caller gives up is the one thing a socket timeout cannot do.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	closeConn := func() {
		stop()
		_ = conn.Close()
	}
	client, err := netsmtp.NewClient(&deadlineConn{Conn: conn, timeout: m.config.timeout}, m.config.host)
	if err != nil {
		closeConn()
		if ctx.Err() != nil {
			return nil, nil, errors.Join(ctx.Err(), err)
		}
		return nil, nil, err
	}
	return client, closeConn, nil
}

func (m *Mailer) converse(client *netsmtp.Client, envelopeFrom, recipient string, data []byte) error {
	if err := client.Hello("localhost"); err != nil {
		return err
	}
	if m.config.startTLS {
		if offered, _ := client.Extension("STARTTLS"); offered {
			if err := client.StartTLS(m.tls); err != nil {
				return err
			}
		} else if m.config.startTLSRequired {
			return fmt.Errorf("STARTTLS is required but %s does not support STARTTLS", m.config.host)
		}
	}
	if m.config.HasCredentials() {
		if err := m.authenticate(client); err != nil {
			return err
		}
	}
	if err := client.Mail(envelopeFrom); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// The server accepted the message. A failure to say goodbye does not undo that.
	_ = client.Quit()
	return nil
}

// tlsConfigFor is built once: a tls.Config must not be mutated while connections use it.
func tlsConfigFor(config Config) *tls.Config {
	base := config.tlsConfig.Clone()
	if base == nil {
		base = &tls.Config{}
	}
	if base.ServerName == "" {
		base.ServerName = config.host
	}
	if base.MinVersion == 0 {
		base.MinVersion = tls.VersionTLS12
	}
	return base
}

// authenticate picks the mechanism from what the server advertises, in the order JavaMail tries
// them: LOGIN, then PLAIN.
func (m *Mailer) authenticate(client *netsmtp.Client) error {
	offered, params := client.Extension("AUTH")
	if !offered {
		return errors.New("authentication is configured but the server does not offer AUTH")
	}
	mechanisms := strings.Fields(strings.ToUpper(params))
	var auth netsmtp.Auth
	switch {
	case contains(mechanisms, "LOGIN"):
		auth = &loginAuth{username: m.config.username, password: m.config.password}
	case contains(mechanisms, "PLAIN"):
		auth = plainAuth{username: m.config.username, password: m.config.password}
	default:
		return fmt.Errorf("the server offers AUTH %s; only LOGIN and PLAIN are supported", params)
	}
	return client.Auth(auth)
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// plainAuth is SASL PLAIN. The standard library's PlainAuth refuses to run over a connection that is
// not TLS (or loopback); this one does not, because whether to speak in the clear is the config's
// decision (StartTLSRequired), made once and visibly, not this type's.
type plainAuth struct{ username, password string }

func (a plainAuth) Start(*netsmtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge for AUTH PLAIN")
	}
	return nil, nil
}

// loginAuth is the LOGIN mechanism: the server asks for the username, then the password.
type loginAuth struct {
	username, password string
	step               int
}

func (a *loginAuth) Start(*netsmtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.username), nil
	case 2:
		return []byte(a.password), nil
	default:
		return nil, errors.New("unexpected server challenge for AUTH LOGIN")
	}
}

// deadlineConn gives every read and every write its own deadline of timeout, which is what the
// connection, read and write timeouts of the Java library mean: a stall, not a total.
type deadlineConn struct {
	net.Conn
	timeout time.Duration
}

func (c *deadlineConn) Read(p []byte) (int, error) {
	if err := c.Conn.SetReadDeadline(time.Now().Add(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

func (c *deadlineConn) Write(p []byte) (int, error) {
	if err := c.Conn.SetWriteDeadline(time.Now().Add(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

// String describes the mailer by its config, with the credentials masked: a mailer is exactly what
// ends up in a log line, and fmt cannot reach the config's own String through an unexported field.
func (m *Mailer) String() string { return "smtp.Mailer[" + m.config.String() + "]" }

// GoString is String for %#v.
func (m *Mailer) GoString() string { return m.String() }
