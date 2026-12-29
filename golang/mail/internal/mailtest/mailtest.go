// Package mailtest is test support shared by the mail packages' tests: constructors that fail the
// test instead of returning an error, a one-entry catalogue, and the loader of the conformance
// fixture the Java and Go libraries both answer. It is NOT API and is imported by _test files only.
package mailtest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
)

// Recipient is a fixed, valid address so a test about rendering does not also have to spell one out.
const Recipient = "recipient@example.com"

// Singleton is a catalogue holding exactly one (templateID, locale) pair.
func Singleton(templateID, locale string, template mail.MailTemplate) mail.TemplateCatalog {
	return mail.CatalogFunc(func(id, loc string) (mail.MailTemplate, bool) {
		if id == templateID && loc == locale {
			return template, true
		}
		return mail.MailTemplate{}, false
	})
}

// Empty is a catalogue that resolves nothing.
func Empty() mail.TemplateCatalog {
	return mail.CatalogFunc(func(string, string) (mail.MailTemplate, bool) { return mail.MailTemplate{}, false })
}

// Renderer builds a renderer over catalog or fails the test.
func Renderer(t testing.TB, catalog mail.TemplateCatalog) *mail.TemplateRenderer {
	t.Helper()
	r, err := mail.NewTemplateRenderer(catalog)
	if err != nil {
		t.Fatalf("NewTemplateRenderer: %v", err)
	}
	return r
}

// RendererFor is a renderer over a catalogue whose only entry is (templateID, locale) -> template.
func RendererFor(t testing.TB, templateID, locale string, template mail.MailTemplate) *mail.TemplateRenderer {
	t.Helper()
	return Renderer(t, Singleton(templateID, locale, template))
}

// Template builds a text-only template or fails the test.
func Template(t testing.TB, subject, body string) mail.MailTemplate {
	t.Helper()
	tmpl, err := mail.NewMailTemplate(subject, body)
	if err != nil {
		t.Fatalf("NewMailTemplate: %v", err)
	}
	return tmpl
}

// HTMLTemplate builds a template with an HTML alternative or fails the test.
func HTMLTemplate(t testing.TB, subject, body, html string) mail.MailTemplate {
	t.Helper()
	tmpl, err := Template(t, subject, body).WithHTMLBody(html)
	if err != nil {
		t.Fatalf("WithHTMLBody: %v", err)
	}
	return tmpl
}

// Mail builds a mail to [Recipient] or fails the test.
func Mail(t testing.TB, templateID, locale string, variables map[string]string) mail.Mail {
	t.Helper()
	return MailTo(t, Recipient, templateID, locale, variables)
}

// MailTo builds a mail or fails the test.
func MailTo(t testing.TB, recipient, templateID, locale string, variables map[string]string) mail.Mail {
	t.Helper()
	m, err := mail.NewMail(recipient, locale, templateID, variables)
	if err != nil {
		t.Fatalf("NewMail: %v", err)
	}
	return m
}

// WithReplyTo applies a Reply-To or fails the test.
func WithReplyTo(t testing.TB, m mail.Mail, replyTo string) mail.Mail {
	t.Helper()
	out, err := m.WithReplyTo(replyTo)
	if err != nil {
		t.Fatalf("WithReplyTo: %v", err)
	}
	return out
}

// Sender builds a sender or fails the test; name may be "".
func Sender(t testing.TB, email, name string) mail.Sender {
	t.Helper()
	s, err := mail.NewSender(email, name)
	if err != nil {
		t.Fatalf("NewSender: %v", err)
	}
	return s
}

// WithHeaders applies the headers, given as name/value pairs, or fails the test.
func WithHeaders(t testing.TB, m mail.Mail, pairs []struct{ Name, Value string }) mail.Mail {
	t.Helper()
	headers := make([]mail.Header, 0, len(pairs))
	for _, p := range pairs {
		h, err := mail.NewHeader(p.Name, p.Value)
		if err != nil {
			t.Fatalf("NewHeader: %v", err)
		}
		headers = append(headers, h)
	}
	out, err := m.WithHeaders(headers)
	if err != nil {
		t.Fatalf("WithHeaders: %v", err)
	}
	return out
}

// Attachment builds an attachment or fails the test.
func Attachment(t testing.TB, filename, contentType string, content []byte) mail.Attachment {
	t.Helper()
	a, err := mail.NewAttachment(filename, contentType, content)
	if err != nil {
		t.Fatalf("NewAttachment: %v", err)
	}
	return a
}

// Conformance is the shared fixture, testdata/conformance.json. The Java library read the
// same file while both lived in this repository.
type Conformance struct {
	LanguageTags []struct {
		Input    string  `json:"input"`
		Expected *string `json:"expected"`
	} `json:"languageTags"`
	HTMLEscape []struct {
		Input    string `json:"input"`
		Expected string `json:"expected"`
	} `json:"htmlEscape"`
	JSONString []struct {
		Input    string `json:"input"`
		Expected string `json:"expected"`
	} `json:"jsonString"`
	Render []struct {
		Name      string            `json:"name"`
		Template  TemplateCase      `json:"template"`
		Variables map[string]string `json:"variables"`
		Expected  *struct {
			Subject  string  `json:"subject"`
			Body     string  `json:"body"`
			HTMLBody *string `json:"htmlBody"`
		} `json:"expected"`
		Refusal *struct {
			Type     string  `json:"type"`
			Variable *string `json:"variable"`
		} `json:"refusal"`
	} `json:"render"`
	RequiredVariables []struct {
		Template TemplateCase `json:"template"`
		Expected []string     `json:"expected"`
	} `json:"requiredVariables"`
	Timeout []struct {
		Input         string `json:"input"`
		ExpectedNanos int64  `json:"expectedNanos"`
		Refused       bool   `json:"refused"`
	} `json:"timeout"`
	Headers []struct {
		Name    string                         `json:"name"`
		Fields  []struct{ Name, Value string } `json:"fields"`
		Refused bool                           `json:"refused"`
	} `json:"headers"`
	Brevo  []WireCase `json:"brevo"`
	Resend []WireCase `json:"resend"`
	SMTP   []SMTPCase `json:"smtp"`
}

// TemplateCase is a template as the fixture writes it; HTMLBody is nil for a text-only one.
type TemplateCase struct {
	Subject  string  `json:"subject"`
	Body     string  `json:"body"`
	HTMLBody *string `json:"htmlBody"`
}

// Build turns the case into a template or fails the test.
func (c TemplateCase) Build(t testing.TB) mail.MailTemplate {
	t.Helper()
	if c.HTMLBody == nil {
		return Template(t, c.Subject, c.Body)
	}
	return HTMLTemplate(t, c.Subject, c.Body, *c.HTMLBody)
}

// WireMail is the message of a wire case, as the fixture writes it.
type WireMail struct {
	Recipient   string                        `json:"recipient"`
	Locale      string                        `json:"locale"`
	Variables   map[string]string             `json:"variables"`
	ReplyTo     string                        `json:"replyTo"`
	Sender      *struct{ Email, Name string } `json:"sender"`
	Attachments []struct {
		Filename      string `json:"filename"`
		ContentType   string `json:"contentType"`
		ContentBase64 string `json:"contentBase64"`
	} `json:"attachments"`
	Headers []struct{ Name, Value string } `json:"headers"`
}

// SMTPCase is one DATA payload the SMTP mailer must write, as lines with the Message-ID, the Date and the
// multipart boundaries normalised (see [NormaliseData]).
type SMTPCase struct {
	Name   string `json:"name"`
	Config struct {
		From    string `json:"from"`
		ReplyTo string `json:"replyTo"`
	} `json:"config"`
	Template     TemplateCase `json:"template"`
	Mail         WireMail     `json:"mail"`
	ExpectedData []string     `json:"expectedData"`
}

// WireCase is one request body an HTTP provider must write, byte for byte.
type WireCase struct {
	Name   string `json:"name"`
	Config struct {
		APIKey      string `json:"apiKey"`
		SenderEmail string `json:"senderEmail"`
		SenderName  string `json:"senderName"`
		ReplyTo     string `json:"replyTo"`
	} `json:"config"`
	Template     TemplateCase `json:"template"`
	Mail         WireMail     `json:"mail"`
	ExpectedBody string       `json:"expectedBody"`
}

// LoadConformance reads testdata/conformance.json, wherever the test runs from.
func LoadConformance(t testing.TB) *Conformance {
	t.Helper()
	_, here, _, _ := runtime.Caller(0) // .../golang/mail/internal/mailtest/mailtest.go
	path := filepath.Join(filepath.Dir(here), "..", "..", "..", "..", "testdata", "conformance.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the conformance fixture: %v", err)
	}
	var c Conformance
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatalf("parsing the conformance fixture: %v", err)
	}
	return &c
}

var (
	messageIDLine = regexp.MustCompile(`^Message-ID: <[0-9a-f]{32}@`)
	boundaryToken = regexp.MustCompile(`[0-9a-f]{60}`)
)

// NormaliseData splits a DATA payload into lines and replaces the three things that differ between runs and
// between the two languages: the random part of the Message-ID, the whole Date value, and each multipart
// boundary, named BOUNDARY-1, BOUNDARY-2 in order of first appearance. Nothing else is touched.
func NormaliseData(data string) []string {
	lines := strings.Split(data, "\r\n")
	names := map[string]string{}
	for i, line := range lines {
		switch {
		case messageIDLine.MatchString(line):
			line = messageIDLine.ReplaceAllString(line, "Message-ID: <MESSAGE-ID@")
		case strings.HasPrefix(line, "Date: "):
			line = "Date: DATE"
		}
		lines[i] = boundaryToken.ReplaceAllStringFunc(line, func(b string) string {
			if _, ok := names[b]; !ok {
				names[b] = fmt.Sprintf("BOUNDARY-%d", len(names)+1)
			}
			return names[b]
		})
	}
	return lines
}
