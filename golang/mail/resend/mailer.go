package resend

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/check"
	"github.com/blagojsk/mail/golang/mail/internal/httpapi"
	"github.com/blagojsk/mail/golang/mail/internal/jsonw"
)

const emailsPath = "/emails"

// nameAddrSpecials are the RFC 5322 specials inside a name-addr's display-name. Left unquoted they
// change what the header means (a comma would split the name into two addresses, a "<" would be
// read as starting the angle-addr early), so a name containing any of them, the double quote
// included, since it would otherwise end the quoted-string before the name does, must be wrapped in
// one.
const nameAddrSpecials = "()<>[]:;@\\,\""

// Mailer is a [mail.Mailer] that posts to Resend's /emails endpoint over net/http.
//
// # What this deliberately does not do, yet
//
//   - No Resend-side templates (template on their API). Template ownership stays with the
//     consumer's [mail.TemplateCatalog]: routing wording through Resend's own template store instead
//     would split a message's text across two systems that version independently, and would make one
//     consumer's mail untestable in the other's suite, since [mail.RecordingMailer] has no way to
//     render a template it does not hold.
//   - No webhooks. Delivery and bounce callbacks, and therefore any deliverability reporting built
//     on them, are a later wave.
//   - No audiences or broadcasts. Resend's marketing API is out of scope; this type speaks to one
//     endpoint for one purpose: sending a message this library already rendered.
//
// # Sender and Reply-To precedence
//
// A mail's own Reply-To wins over [Config.ReplyTo] when both are present: the per-message address is
// the more specific statement, and a caller who set one meant it. The config's value is what applies
// when a message sets none. A [mail.Sender] works the same way against [Config.SenderEmail] and
// [Config.SenderName], and takes both fields together: a message sending as another identity does
// not keep the configured display name.
//
// A Mailer is safe for concurrent use: build one and share it.
type Mailer struct {
	config   Config
	renderer *mail.TemplateRenderer
	client   *http.Client
	endpoint string
}

// MailerOption configures a [Mailer].
type MailerOption func(*Mailer)

// WithHTTPClient makes the mailer use the consumer's own client: a shared connection pool, an
// outbound proxy configured on the client rather than here. The mailer's default client never
// follows a redirect, because a redirect would replay the authorization header at whatever host it
// names; a client supplied here is the consumer's responsibility in that respect.
func WithHTTPClient(client *http.Client) MailerOption {
	return func(m *Mailer) { m.client = client }
}

// NewMailer builds a mailer. Its default HTTP client has a connect timeout of config.Timeout().
func NewMailer(config Config, renderer *mail.TemplateRenderer, options ...MailerOption) (*Mailer, error) {
	if config.apiKey == "" {
		return nil, check.Invalid("config", "config must not be the zero value; use NewConfig")
	}
	if renderer == nil {
		return nil, check.Invalid("renderer", "renderer must not be nil")
	}
	m := &Mailer{config: config, renderer: renderer, endpoint: config.baseURL + emailsPath}
	for _, option := range options {
		option(m)
	}
	if m.client == nil {
		m.client = httpapi.NewClient(config.timeout)
	}
	return m, nil
}

// Send renders the mail and posts it. Rendering comes first, before anything touches the network: a
// template bug must never surface as an HTTP failure, and this is what guarantees Resend sees zero
// requests for a mail that never had valid text to send.
//
// It returns [mail.TemplateNotFoundError] if the catalogue has no template for the id and locale,
// [mail.TemplateRenderingError] if a placeholder has no variable or the rendered subject is not a
// legal header value, and [mail.TransportError] if Resend refused the request (the status and up to
// 500 characters of its answer) or could not be reached.
func (m *Mailer) Send(ctx context.Context, msg mail.Mail) error {
	rendered, err := m.renderer.Render(msg)
	if err != nil {
		return err
	}
	return httpapi.Post(ctx, m.client, "Resend", m.endpoint, [][2]string{
		{"authorization", "Bearer " + m.config.apiKey},
		{"content-type", "application/json"},
		{"accept", "application/json"},
	}, m.requestBody(rendered), m.config.timeout)
}

func (m *Mailer) requestBody(rendered mail.RenderedMail) string {
	var json strings.Builder
	// A message's own sender wins over the config's, for the same reason its own Reply-To does: the
	// per-message identity is the more specific statement. Neither address is this library's; one
	// is the consumer's configuration, the other the consumer's data.
	senderEmail, senderName := m.config.senderEmail, m.config.senderName
	if sender, ok := rendered.Sender(); ok {
		senderEmail, senderName = sender.Email(), sender.Name()
	}
	json.WriteString(`{"from":`)
	jsonw.AppendString(&json, fromAddress(senderEmail, senderName))
	json.WriteString(`,"to":[`)
	jsonw.AppendString(&json, rendered.Recipient())
	json.WriteString(`]`)
	// The Mail's own replyTo, carried through unchanged by RenderedMail, takes precedence; the
	// config's is the fallback for a message that set none.
	replyTo := m.config.replyTo
	if rendered.HasReplyTo() {
		replyTo = rendered.ReplyTo()
	}
	if replyTo != "" {
		json.WriteString(`,"reply_to":`)
		jsonw.AppendString(&json, replyTo)
	}
	json.WriteString(`,"subject":`)
	jsonw.AppendString(&json, rendered.Subject())
	json.WriteString(`,"text":`)
	jsonw.AppendString(&json, rendered.Body())
	// Absent, not empty, for a text-only template: an empty html here would be an HTML body that
	// renders to nothing, which is a blank mail rather than a plain-text one.
	if html, ok := rendered.HTMLBody(); ok {
		json.WriteString(`,"html":`)
		jsonw.AppendString(&json, html)
	}
	appendAttachments(&json, rendered)
	appendHeaders(&json, rendered)
	json.WriteString(`}`)
	return json.String()
}

// fromAddress writes Resend's from, which is one string, not Brevo's {email,name} object, so this
// package writes the RFC 5322 name-addr format itself: the bare address with no display name, and
// Name <address> with one. A non-ASCII display name is written here as UTF-8 in the JSON body; it
// is Resend's job to encode that into the header it sends, not this library's to claim it does.
func fromAddress(email, name string) string {
	if name == "" {
		return email
	}
	display := name
	if strings.ContainsAny(name, nameAddrSpecials) {
		display = `"` + escapeForQuotedString(name) + `"`
	}
	return display + " <" + email + ">"
}

func escapeForQuotedString(name string) string {
	var escaped strings.Builder
	for i := 0; i < len(name); i++ {
		if c := name[i]; c == '\\' || c == '"' {
			escaped.WriteByte('\\')
		}
		escaped.WriteByte(name[i])
	}
	return escaped.String()
}

// appendAttachments writes Resend's attachments array: filename and base64 content, no media type.
// Resend derives the type from the filename's extension when content_type is absent, which is why
// [mail.Attachment.ContentType] reaches SMTP and not this wire. Their account-wide total size limit
// applies and is not restated in this library; a message over it comes back as a refusal with their
// own wording.
func appendAttachments(json *strings.Builder, rendered mail.RenderedMail) {
	if !rendered.HasAttachments() {
		return
	}
	json.WriteString(`,"attachments":[`)
	for i, attachment := range rendered.Attachments() {
		if i > 0 {
			json.WriteByte(',')
		}
		json.WriteString(`{"filename":`)
		jsonw.AppendString(json, attachment.Filename())
		json.WriteString(`,"content":`)
		jsonw.AppendString(json, base64.StdEncoding.EncodeToString(attachment.Content()))
		json.WriteString(`}`)
	}
	json.WriteString(`]`)
}

// appendHeaders writes the mail's extra header fields as the headers object, in their order.
func appendHeaders(json *strings.Builder, rendered mail.RenderedMail) {
	if !rendered.HasHeaders() {
		return
	}
	json.WriteString(`,"headers":`)
	separator := byte('{')
	for _, header := range rendered.Headers() {
		json.WriteByte(separator)
		separator = ','
		jsonw.AppendString(json, header.Name())
		json.WriteByte(':')
		jsonw.AppendString(json, header.Value())
	}
	json.WriteByte('}')
}

// String describes the mailer by its config, with the API key masked: a mailer is exactly what ends
// up in a log line, and fmt cannot reach the config's own String through an unexported field.
func (m *Mailer) String() string { return "Mailer[" + m.config.String() + "]" }

// GoString is String for %#v.
func (m *Mailer) GoString() string { return m.String() }
