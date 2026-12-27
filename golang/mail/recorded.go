package mail

// RecordedMail is one mail a [RecordingMailer] captured: the request that was made AND the finished
// text it became.
//
// Both halves matter. The request answers "did the right code path fire, for the right person, in
// their language"; the rendered text answers "and does it say what we think it says". A double that
// kept only template ids passes happily while the wording drifts, the placeholders go stale, and
// the legally required sentence quietly disappears from a template nobody re-read.
type RecordedMail struct {
	mail     Mail
	rendered RenderedMail
}

// NewRecordedMail pairs a request with the text it became.
func NewRecordedMail(mail Mail, rendered RenderedMail) RecordedMail {
	return RecordedMail{mail: mail, rendered: rendered}
}

// Mail is the request that was made.
func (r RecordedMail) Mail() Mail { return r.mail }

// Rendered is the finished text it became.
func (r RecordedMail) Rendered() RenderedMail { return r.rendered }

// Recipient is the destination address.
func (r RecordedMail) Recipient() string { return r.rendered.recipient }

// Locale is the normalised language tag the mail asked for.
func (r RecordedMail) Locale() string { return r.mail.locale }

// TemplateID is the template the mail asked for.
func (r RecordedMail) TemplateID() string { return r.mail.templateID }

// Variables returns a copy of the values the mail supplied.
func (r RecordedMail) Variables() map[string]string { return r.mail.Variables() }

// Subject is post-substitution.
func (r RecordedMail) Subject() string { return r.rendered.subject }

// Body is post-substitution.
func (r RecordedMail) Body() string { return r.rendered.body }

// HTMLBody is post-substitution and HTML-escaped; ok is false when the template had no HTML body.
func (r RecordedMail) HTMLBody() (htmlBody string, ok bool) { return r.rendered.HTMLBody() }

// HasHTMLBody reports whether the template had an HTML body.
func (r RecordedMail) HasHTMLBody() bool { return r.rendered.hasHTML }

// Attachments returns the files this mail carried, in order; empty for none.
func (r RecordedMail) Attachments() []Attachment { return r.rendered.Attachments() }

// Headers returns the extra header fields this mail carried, in order; empty for none.
func (r RecordedMail) Headers() []Header { return r.rendered.Headers() }

// Sender is the mail's own sender identity; ok is false when the transport's From applied.
func (r RecordedMail) Sender() (sender Sender, ok bool) { return r.rendered.Sender() }

// String formats the capture for a log line.
func (r RecordedMail) String() string {
	return "RecordedMail[mail=" + r.mail.String() + ", rendered=" + r.rendered.String() + "]"
}

// GoString keeps %#v from printing attachment bytes.
func (r RecordedMail) GoString() string { return r.String() }
