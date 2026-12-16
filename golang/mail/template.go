package mail

import (
	"strings"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// MailTemplate is the unsubstituted text of one message in one language, as a [TemplateCatalog]
// holds it.
//
// No wording ships in this library. Not a greeting, not a signature, not a fallback subject: every
// character a recipient reads comes from the consumer's own catalogue. Product text is a product's,
// and two products sharing this library must not end up sharing a sentence neither of them wrote.
// Formatting is the same story: a date, a price or a quantity is substituted as the string the
// consumer already formatted, because "1.234,56 ден." and "€1,234.56" are decisions belonging to a
// product's own locale conventions, not to a mail transport.
//
// The HTML body is the alternative, never the message. The text body is mandatory and the HTML one
// is not, in that order and not the other way round. A message with no text part is one a
// plain-text client, a screen reader and a spam filter all read worse than they had to, and the
// text version is also what a consumer's own suite asserts on. Both bodies are substituted from
// the same variables, so they cannot disagree about what the message says, but only the HTML one
// escapes what it substitutes, because only there is a value ambiguous with markup. See
// [TemplateRenderer].
type MailTemplate struct {
	subject  string
	body     string
	htmlBody string
	hasHTML  bool
}

// NewMailTemplate builds a text-only template. The subject is a single header line (no line break,
// before or after substitution) and the body is plain text whose line breaks are yours to place.
//
// A line break in the subject is caught twice: here, where a template author's stray newline is
// cheapest to fix, and again after substitution in [TemplateRenderer], where a variable VALUE can
// introduce one that no reading of the template would reveal.
func NewMailTemplate(subject, body string) (MailTemplate, error) {
	if check.IsBlank(subject) {
		return MailTemplate{}, check.Invalid("subject", "subject must not be blank")
	}
	if check.IsBlank(body) {
		return MailTemplate{}, check.Invalid("body", "body must not be blank")
	}
	if strings.ContainsAny(subject, "\r\n") {
		return MailTemplate{}, check.Invalid("subject", "subject must not contain a line break")
	}
	return MailTemplate{subject: subject, body: body}, nil
}

// WithHTMLBody returns a copy with an HTML alternative. The markup is yours; the values
// substituted into it are escaped.
//
// A blank body is refused rather than normalised to "no HTML body": a catalogue that produced an
// empty string meant to produce something, and silently sending the text-only version is the
// failure nobody sees until a recipient reads a mail that lost its formatting. A text-only template
// simply never calls this.
func (t MailTemplate) WithHTMLBody(htmlBody string) (MailTemplate, error) {
	if check.IsBlank(htmlBody) {
		return MailTemplate{}, check.Invalid("htmlBody", "htmlBody must not be blank — leave it out for a text-only template")
	}
	t.htmlBody = htmlBody
	t.hasHTML = true
	return t, nil
}

// Subject is the unsubstituted subject line.
func (t MailTemplate) Subject() string { return t.subject }

// Body is the unsubstituted plain-text body.
func (t MailTemplate) Body() string { return t.body }

// HTMLBody is the unsubstituted HTML alternative; ok is false for a text-only template.
func (t MailTemplate) HTMLBody() (htmlBody string, ok bool) { return t.htmlBody, t.hasHTML }

// HasHTMLBody reports whether the template has an HTML alternative.
func (t MailTemplate) HasHTMLBody() bool { return t.hasHTML }

// TemplateCatalog is the consumer's own store of message text: (templateID, locale) in, a
// [MailTemplate] out.
//
// Implementing this is the one thing a consumer must do to use this library, and that is the point.
// Wording, tone, legal phrasing and which languages exist at all are product decisions with a
// product's release cadence; a library holding them would need a version bump and two dependency
// updates before either product could fix a typo.
//
// # Fallback is yours, and the library does none
//
// Resolve is the ONLY place a language chain exists. One product may fall back from a regional tag
// to its base language, another from every language to a single authoritative one, a third not at
// all because a missing translation must fail loudly before release. This library cannot pick for
// them and does not try: ok == false is a [TemplateNotFoundError], never a guess and never a
// substitute language. No language is named anywhere in this library, deliberately: there is no
// default locale, no "English is the fallback", and no built-in ordering of tags.
//
// locale arrives normalised by [NewMail] (BCP 47 case), so an implementation may compare tags
// directly. Implementations must be safe for concurrent use; a mailer holds one for its lifetime.
type TemplateCatalog interface {
	// Resolve returns the template, or ok == false if this catalogue has nothing for this
	// combination, including after whatever fallback chain the implementation applies.
	Resolve(templateID, locale string) (tmpl MailTemplate, ok bool)
}

// CatalogFunc adapts a function to a [TemplateCatalog].
type CatalogFunc func(templateID, locale string) (MailTemplate, bool)

// Resolve calls f.
func (f CatalogFunc) Resolve(templateID, locale string) (MailTemplate, bool) {
	return f(templateID, locale)
}
