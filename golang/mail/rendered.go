package mail

import (
	"fmt"
	"slices"
	"strings"
)

// RenderedMail is what a transport actually sends: an address and finished text, with every
// placeholder resolved.
//
// Produced by [TemplateRenderer.Render] inside a [Mailer], never handed in from outside: the point
// of rendering late is that [RecordingMailer] captures the same value a real transport would have
// written to the wire.
//
// Not everything here is rendered. The Reply-To, the sender and the attachments travel through
// unchanged, because a transport should read ONE value to write a message rather than reach back
// into the [Mail] for the parts substitution did not touch.
//
// A RenderedMail is immutable; the With methods return a modified copy.
type RenderedMail struct {
	recipient   string
	subject     string
	body        string
	htmlBody    string
	hasHTML     bool
	replyTo     string
	sender      *Sender
	attachments []Attachment
	headers     []Header
}

// NewRenderedMail builds a rendered mail with a text body only. A custom [Mailer] that wants to
// test its transport without a catalogue can build one by hand; everything else gets it from
// [TemplateRenderer.Render].
func NewRenderedMail(recipient, subject, body string) RenderedMail {
	return RenderedMail{recipient: recipient, subject: subject, body: body}
}

// WithHTMLBody returns a copy with the substituted HTML alternative. An empty string is an HTML
// body that renders to nothing, which is not the same as having none.
func (r RenderedMail) WithHTMLBody(htmlBody string) RenderedMail {
	r.htmlBody = htmlBody
	r.hasHTML = true
	return r
}

// WithReplyTo returns a copy with the effective Reply-To; "" for none.
func (r RenderedMail) WithReplyTo(replyTo string) RenderedMail {
	r.replyTo = replyTo
	return r
}

// WithSender returns a copy sent as this identity.
func (r RenderedMail) WithSender(sender Sender) RenderedMail {
	r.sender = &sender
	return r
}

// WithAttachments returns a copy carrying these files; the list is copied.
func (r RenderedMail) WithAttachments(attachments []Attachment) RenderedMail {
	r.attachments = slices.Clone(attachments)
	return r
}

// WithHeaders returns a copy carrying these extra header fields; the list is copied. It refuses what
// [Mail.WithHeaders] refuses.
func (r RenderedMail) WithHeaders(headers []Header) (RenderedMail, error) {
	if err := checkHeaders(headers); err != nil {
		return RenderedMail{}, err
	}
	r.headers = slices.Clone(headers)
	return r, nil
}

// Headers returns a copy of the mail's extra header fields, in order; empty for none.
func (r RenderedMail) Headers() []Header { return slices.Clone(r.headers) }

// HasHeaders reports whether the mail carries any extra header field.
func (r RenderedMail) HasHeaders() bool { return len(r.headers) > 0 }

// Recipient is the destination address.
func (r RenderedMail) Recipient() string { return r.recipient }

// Subject is the substituted subject, one header line.
func (r RenderedMail) Subject() string { return r.subject }

// Body is the substituted plain-text body, with values verbatim.
func (r RenderedMail) Body() string { return r.body }

// HTMLBody is the substituted HTML alternative; ok is false when the template had none.
func (r RenderedMail) HTMLBody() (htmlBody string, ok bool) { return r.htmlBody, r.hasHTML }

// HasHTMLBody reports whether the template had an HTML alternative.
func (r RenderedMail) HasHTMLBody() bool { return r.hasHTML }

// ReplyTo is the mail's own Reply-To, or "" for none; a transport applies its configured one then.
func (r RenderedMail) ReplyTo() string { return r.replyTo }

// HasReplyTo reports whether the mail carried its own Reply-To.
func (r RenderedMail) HasReplyTo() bool { return r.replyTo != "" }

// Sender is the mail's own sender identity; ok is false to send as the transport's From.
func (r RenderedMail) Sender() (sender Sender, ok bool) {
	if r.sender == nil {
		return Sender{}, false
	}
	return *r.sender, true
}

// HasSender reports whether the mail carried its own sender.
func (r RenderedMail) HasSender() bool { return r.sender != nil }

// Attachments returns a copy of the mail's files; empty for none.
func (r RenderedMail) Attachments() []Attachment { return slices.Clone(r.attachments) }

// HasAttachments reports whether the mail carries any file.
func (r RenderedMail) HasAttachments() bool { return len(r.attachments) > 0 }

// String formats the mail for a log line. Attachments appear by size, never by content.
func (r RenderedMail) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "RenderedMail[recipient=%s, subject=%s, body=%s", r.recipient, r.subject, r.body)
	if r.hasHTML {
		fmt.Fprintf(&b, ", htmlBody=%s", r.htmlBody)
	}
	fmt.Fprintf(&b, ", replyTo=%s, attachments=%v", r.replyTo, attachmentStrings(r.attachments))
	if r.sender != nil {
		fmt.Fprintf(&b, ", sender=%s <%s>", r.sender.name, r.sender.email)
	}
	if len(r.headers) > 0 {
		fmt.Fprintf(&b, ", headers=%v", r.headers)
	}
	b.WriteString("]")
	return b.String()
}

// GoString keeps %#v from printing attachment bytes.
func (r RenderedMail) GoString() string { return r.String() }
