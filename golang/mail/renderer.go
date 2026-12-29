package mail

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/blagojsk/mail/golang/mail/internal/check"
	"github.com/blagojsk/mail/golang/mail/internal/htmlesc"
)

// placeholder is {{name}}, exactly that, with no spaces inside the braces. Names are letters,
// digits, _, . and -. One spelling per placeholder, so a template cannot contain "{{ name }}" and
// "{{name}}" and mean the same thing while only one of them resolves.
var placeholder = regexp.MustCompile(`\{\{([A-Za-z0-9_.-]+)}}`)

// TemplateRenderer resolves a [Mail] against a [TemplateCatalog] and substitutes its variables.
//
// # The syntax
//
// {{name}}, exactly that. Substitution is single-pass: a variable whose VALUE contains {{other}} is
// inserted literally and never re-scanned. A value is data, often typed by a user, and data that
// can name another variable is a way to read one that was not meant for this message.
//
// # Strictness
//
// A placeholder with no matching variable is an error. The alternative, substituting an empty
// string, produces a mail that is delivered, permanent, and wrong in a way nobody sees: an order
// confirmation reading "Total: " goes out looking fine to every automated check and is noticed by
// the customer. A template naming a variable its caller does not supply is a programming error, and
// the honest place for it is the sender's stack trace.
//
// Variables supplied but never referenced are fine, silently. One map often serves several
// templates and several languages, and forcing a caller to trim it per template buys nothing.
//
// To pin the agreement the other way, that a template needs exactly what a consumer supplies,
// assert on [RequiredVariables] in a test. That is what it is for: it turns "somebody will notice in
// production" into a failing build.
//
// # The HTML body escapes what it substitutes
//
// A template's HTML body is substituted from the same variables as its text body, by the same
// strict rules, but every value going into it is HTML-escaped first. A variable is data and the
// template author writes the markup; a value that could close a tag or open a link would otherwise
// let whoever typed it write markup instead. The subject and the text body are substituted
// verbatim, because neither is markup.
//
// A TemplateRenderer is safe for concurrent use if its catalogue is.
type TemplateRenderer struct {
	catalog TemplateCatalog
}

// NewTemplateRenderer builds a renderer over the consumer's catalogue.
func NewTemplateRenderer(catalog TemplateCatalog) (*TemplateRenderer, error) {
	if catalog == nil {
		return nil, check.Invalid("catalog", "catalog must not be nil")
	}
	return &TemplateRenderer{catalog: catalog}, nil
}

// Render substitutes the mail's variables into its template.
//
// It returns a [TemplateNotFoundError] if the catalogue has nothing for this id and locale, and a
// [TemplateRenderingError] if a placeholder has no variable or a substituted value put a line break
// in the subject.
func (r *TemplateRenderer) Render(mail Mail) (RenderedMail, error) {
	template, err := r.require(mail.templateID, mail.locale)
	if err != nil {
		return RenderedMail{}, err
	}
	subject, err := substitute(template.subject, mail, "subject", verbatim)
	if err != nil {
		return RenderedMail{}, err
	}
	body, err := substitute(template.body, mail, "body", verbatim)
	if err != nil {
		return RenderedMail{}, err
	}
	rendered := RenderedMail{
		recipient:   mail.recipient,
		subject:     subject,
		body:        body,
		replyTo:     mail.replyTo,
		sender:      mail.sender,
		attachments: slices.Clone(mail.attachments),
	}
	if rendered, err = rendered.WithHeaders(mail.headers); err != nil {
		return RenderedMail{}, err
	}
	if template.hasHTML {
		html, err := substitute(template.htmlBody, mail, "HTML body", htmlesc.Escape)
		if err != nil {
			return RenderedMail{}, err
		}
		rendered.htmlBody = html
		rendered.hasHTML = true
	}
	// The template's own subject was checked for line breaks when it was constructed; this catches
	// the one a variable's value carried in, which is the case no review of the catalogue could
	// have found.
	if strings.ContainsAny(subject, "\r\n") {
		return RenderedMail{}, NewTemplateRenderingError(mail.templateID, "",
			"a substituted value put a line break in the subject of template '"+mail.templateID+
				"' — a subject is one header line, and a break in it injects headers")
	}
	return rendered, nil
}

// RequiredVariables returns every variable name the template's subject and bodies reference, in the
// order they first appear, each once.
//
// For consumer tests: assert that what a call site supplies matches this, and a template edited to
// name a new variable fails the build instead of failing at the moment the mail is sent for real.
func RequiredVariables(template MailTemplate) []string {
	var names []string
	seen := map[string]bool{}
	collect := func(text string) {
		for _, match := range placeholder.FindAllStringSubmatch(text, -1) {
			if !seen[match[1]] {
				seen[match[1]] = true
				names = append(names, match[1])
			}
		}
	}
	collect(template.subject)
	collect(template.body)
	if template.hasHTML {
		collect(template.htmlBody)
	}
	return names
}

// RequiredVariables is the same, for a template this renderer's catalogue holds. It returns a
// [TemplateNotFoundError] if the catalogue has nothing for this id and locale.
func (r *TemplateRenderer) RequiredVariables(templateID, locale string) ([]string, error) {
	template, err := r.require(templateID, locale)
	if err != nil {
		return nil, err
	}
	return RequiredVariables(template), nil
}

// require is the catalogue's answer, or the one refusal this library makes on its behalf. Fallback
// belongs to the catalogue (see [TemplateCatalog]); an empty answer is final here.
func (r *TemplateRenderer) require(templateID, locale string) (MailTemplate, error) {
	template, ok := r.catalog.Resolve(templateID, locale)
	if !ok {
		return MailTemplate{}, &TemplateNotFoundError{TemplateID: templateID, Locale: locale}
	}
	return template, nil
}

// verbatim is for the subject and the text body: neither is markup, so a value goes in exactly as
// supplied.
func verbatim(value string) string { return value }

func substitute(text string, mail Mail, part string, escape func(string) string) (string, error) {
	var out strings.Builder
	last := 0
	for _, loc := range placeholder.FindAllStringSubmatchIndex(text, -1) {
		name := text[loc[2]:loc[3]]
		value, ok := mail.variables[name]
		if !ok {
			return "", NewTemplateRenderingError(mail.templateID, name,
				"template '"+mail.templateID+"' ("+mail.locale+") references {{"+name+"}} in its "+
					part+", which was not supplied; supplied: "+suppliedNames(mail.variables))
		}
		out.WriteString(text[last:loc[0]])
		// Escaping runs first: it is the value that is data, and the markup around it is the
		// template author's. The value is written as is, never re-scanned.
		out.WriteString(escape(value))
		last = loc[1]
	}
	out.WriteString(text[last:])
	return out.String(), nil
}

// suppliedNames lists the variable names in sorted order, "[a, b]", for an error message.
func suppliedNames(variables map[string]string) string {
	names := make([]string, 0, len(variables))
	for name := range variables {
		names = append(names, name)
	}
	sort.Strings(names)
	return "[" + strings.Join(names, ", ") + "]"
}
