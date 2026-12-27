package mail

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// Mail is one transactional message, named rather than written: WHO it goes to, WHICH template
// says it, in WHICH language, and the values that template needs.
//
// Every part is a plain standard-library type on purpose. This library never sees a consumer's
// domain: no User, no Subscription, no Order appears in any signature here, and none ever may. The
// alternative was tried: a mail service taking domain entities cannot be shared between two
// products, cannot be tested without building the entity graph the template happens to walk, and
// grows a new method every time a new message is added. A recipient is an address; the rest is a
// template id and a map.
//
// Rendering is deferred. A Mail is a request to send, not text: [TemplateRenderer] turns it into a
// [RenderedMail] inside the [Mailer], so what a [RecordingMailer] captures in a test is the same
// text a real transport puts on the wire.
//
// A Mail is immutable. Its variables, attachments and headers are copied on the way in and on the way
// out, and the With methods return a modified copy.
type Mail struct {
	recipient   string
	locale      string
	templateID  string
	variables   map[string]string
	replyTo     string
	attachments []Attachment
	sender      *Sender
	headers     []Header
}

// NewMail builds a mail with no Reply-To of its own (the transport's configured one, if any,
// applies), no attachments and no sender.
//
// It rejects what cannot be a message rather than what merely looks unusual. Every address goes
// through the same rule at construction, so every transport in this library and every one added
// later inherits it instead of each remembering. A recipient carrying CR or LF is refused because
// those characters end a header over SMTP.
//
// locale is an IETF language tag, normalised: case-normalised as BCP 47 prescribes, so a catalogue
// keyed on "mk" is not missed by a caller who passed "MK". An ill-formed tag ("mk_MK",
// "macedonian") is refused here, where the caller's own mistake is still visible, rather than
// becoming a catalogue lookup that finds nothing. templateID is the key a [TemplateCatalog]
// resolves; this library never interprets it. variables are the substitution values; nil means
// none.
//
// Failures match [ErrInvalid], NOT [ErrMail]: a malformed Mail is a bug in the calling code,
// discovered before anything was attempted, and it is a different thing from a mail that could not
// be delivered.
func NewMail(recipient, locale, templateID string, variables map[string]string) (Mail, error) {
	to, err := check.Address(recipient, "recipient")
	if err != nil {
		return Mail{}, err
	}
	tag, err := languageTag(locale)
	if err != nil {
		return Mail{}, err
	}
	id, err := check.RequireText(templateID, "templateId")
	if err != nil {
		return Mail{}, err
	}
	return Mail{
		recipient:  to,
		locale:     tag,
		templateID: id,
		variables:  maps.Clone(variables),
	}, nil
}

// WithReplyTo returns a copy with this message's own Reply-To, which takes precedence over the
// transport's configured one. A blank string clears it. Where a reply should go and who a message
// is from are separate decisions, so the sender is untouched.
func (m Mail) WithReplyTo(replyTo string) (Mail, error) {
	if check.IsBlank(replyTo) {
		m.replyTo = ""
		return m, nil
	}
	address, err := check.Address(replyTo, "replyTo")
	if err != nil {
		return Mail{}, err
	}
	m.replyTo = address
	return m, nil
}

// WithAttachments returns a copy carrying these files, replacing any it already had. The list is
// copied.
func (m Mail) WithAttachments(attachments []Attachment) Mail {
	m.attachments = slices.Clone(attachments)
	return m
}

// WithSender returns a copy to be sent as that identity instead of the transport's configured
// From. Reply-To is untouched: who a message is from and where a reply should go are separate
// decisions, and a consumer overriding the first rarely means the second.
func (m Mail) WithSender(sender Sender) Mail {
	m.sender = &sender
	return m
}

// WithHeaders returns a copy carrying these extra header fields, in this order, replacing any it
// already had. SMTP writes them as header lines; Brevo and Resend receive them in their "headers"
// object. It refuses, matching [ErrInvalid], a zero [Header] and a name repeated ignoring case. The
// list is copied.
func (m Mail) WithHeaders(headers []Header) (Mail, error) {
	seen := map[string]bool{}
	for _, h := range headers {
		if h.name == "" {
			return Mail{}, check.Invalid("headers", "a header must not be the zero value; use NewHeader")
		}
		// NewHeader admits only ASCII names, so this is exactly ignoring case.
		lower := strings.ToLower(h.name)
		if seen[lower] {
			return Mail{}, check.Invalid("headers", "header %s is repeated", h.name)
		}
		seen[lower] = true
	}
	m.headers = slices.Clone(headers)
	return m, nil
}

// Headers returns a copy of the extra header fields, in order; empty for none.
func (m Mail) Headers() []Header { return slices.Clone(m.headers) }

// HasHeaders reports whether this message carries any extra header field.
func (m Mail) HasHeaders() bool { return len(m.headers) > 0 }

// Recipient is the destination address, trimmed.
func (m Mail) Recipient() string { return m.recipient }

// Locale is the normalised IETF language tag.
func (m Mail) Locale() string { return m.locale }

// TemplateID is the key a [TemplateCatalog] resolves.
func (m Mail) TemplateID() string { return m.templateID }

// Variables returns a copy of the substitution values; changing it changes nothing in the Mail.
func (m Mail) Variables() map[string]string {
	if m.variables == nil {
		return map[string]string{}
	}
	return maps.Clone(m.variables)
}

// ReplyTo is this message's own Reply-To, or "" for none. See [Mail.HasReplyTo].
func (m Mail) ReplyTo() string { return m.replyTo }

// HasReplyTo reports whether this message carries its own Reply-To.
func (m Mail) HasReplyTo() bool { return m.replyTo != "" }

// Attachments returns a copy of the files this message carries; empty for none.
func (m Mail) Attachments() []Attachment { return slices.Clone(m.attachments) }

// HasAttachments reports whether this message carries any file.
func (m Mail) HasAttachments() bool { return len(m.attachments) > 0 }

// Sender is the identity this message is sent as; ok is false when the transport's configured From
// applies.
func (m Mail) Sender() (sender Sender, ok bool) {
	if m.sender == nil {
		return Sender{}, false
	}
	return *m.sender, true
}

// HasSender reports whether this message carries its own sender.
func (m Mail) HasSender() bool { return m.sender != nil }

// String formats the mail for a log line. Attachments appear by size, never by content.
func (m Mail) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Mail[recipient=%s, locale=%s, templateId=%s, variables=%v, replyTo=%s, attachments=%v",
		m.recipient, m.locale, m.templateID, m.variables, m.replyTo, attachmentStrings(m.attachments))
	if m.sender != nil {
		fmt.Fprintf(&b, ", sender=%s <%s>", m.sender.name, m.sender.email)
	}
	if len(m.headers) > 0 {
		fmt.Fprintf(&b, ", headers=%v", m.headers)
	}
	b.WriteString("]")
	return b.String()
}

func attachmentStrings(attachments []Attachment) []string {
	out := make([]string, len(attachments))
	for i, a := range attachments {
		out[i] = a.String()
	}
	return out
}

// languageTag case-normalises the tag, and refuses an ill-formed one.
func languageTag(locale string) (string, error) {
	text, err := check.RequireText(locale, "locale")
	if err != nil {
		return "", err
	}
	trimmed := check.JavaTrim(text)
	normalised, ok := normaliseLanguageTag(trimmed)
	if !ok {
		return "", check.Invalid("locale", "locale must be an IETF language tag such as \"mk\" or \"en-US\", was: %s", trimmed)
	}
	return normalised, nil
}

// GoString keeps %#v from printing attachment bytes.
func (m Mail) GoString() string { return m.String() }
