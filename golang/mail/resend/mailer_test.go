package resend_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/resend"
)

const emailsPath = "/emails"

// recordedRequest is what the stub saw: THE WIRE, not a round trip through something that echoes it.
type recordedRequest struct {
	Method   string
	Path     string
	RawQuery string
	Header   http.Header
	Body     string
}

// stub is the httptest counterpart of the Java WireMock extension: it records every request and
// answers with a configurable status, body and delay.
type stub struct {
	server *httptest.Server
	done   chan struct{}

	mu       sync.Mutex
	requests []recordedRequest
	status   int
	body     string
	delay    time.Duration
	location string

	// arrived receives one value per request, as soon as it has been read and before any delay.
	arrived chan struct{}
}

func newStub(t *testing.T) *stub {
	t.Helper()
	s := &stub{status: 200, body: `{"id":"abc"}`, done: make(chan struct{}), arrived: make(chan struct{}, 64)}
	s.server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.server.Close)
	t.Cleanup(func() { close(s.done) }) // runs first: releases any handler still sleeping
	return s
}

func (s *stub) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, recordedRequest{
		Method: r.Method, Path: r.URL.Path, RawQuery: r.URL.RawQuery, Header: r.Header.Clone(), Body: string(body),
	})
	status, answer, delay, location := s.status, s.body, s.delay, s.location
	s.mu.Unlock()
	s.arrived <- struct{}{}

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if location != "" {
		w.Header().Set("Location", location)
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, answer)
}

// stubStatus is the Java stubStatus: every POST is answered with this status and body.
func (s *stub) stubStatus(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

func (s *stub) stubDelay(delay time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delay = delay
}

func (s *stub) stubRedirect(status int, location string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.location = status, location
}

func (s *stub) all() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recordedRequest(nil), s.requests...)
}

// onlyRequest asserts exactly one request arrived and returns it.
func (s *stub) onlyRequest(t *testing.T) recordedRequest {
	t.Helper()
	requests := s.all()
	if len(requests) != 1 {
		t.Fatalf("the stub saw %d requests, want exactly 1: %+v", len(requests), requests)
	}
	return requests[0]
}

// config is the Java config(): the test API key, a sender, the stub as base URL and a 5 s timeout.
func (s *stub) config(t *testing.T, options ...resend.Option) resend.Config {
	t.Helper()
	all := append([]resend.Option{resend.WithBaseURL(s.server.URL), resend.WithTimeout(5 * time.Second)}, options...)
	return mustConfig(t, "test-api-key", "sender@example.com", all...)
}

func newMailer(t *testing.T, config resend.Config, renderer *mail.TemplateRenderer, options ...resend.MailerOption) *resend.Mailer {
	t.Helper()
	mailer, err := resend.NewMailer(config, renderer, options...)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}
	return mailer
}

// welcomeRenderer is the Java rendererFor("welcome", "en", template).
func welcomeRenderer(t *testing.T, template mail.MailTemplate) *mail.TemplateRenderer {
	t.Helper()
	return mailtest.RendererFor(t, "welcome", "en", template)
}

func welcomeMail(t *testing.T, variables map[string]string) mail.Mail {
	t.Helper()
	return mailtest.MailTo(t, "to@example.com", "welcome", "en", variables)
}

func send(t *testing.T, mailer *resend.Mailer, msg mail.Mail) {
	t.Helper()
	if err := mailer.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

// requireTransportError asserts err is a mail.TransportError (and so a mail.ErrMail, not an
// mail.ErrInvalid) and returns it.
func requireTransportError(t *testing.T, err error) *mail.TransportError {
	t.Helper()
	if err == nil {
		t.Fatal("Send succeeded, want a TransportError")
	}
	var transport *mail.TransportError
	if !errors.As(err, &transport) {
		t.Fatalf("Send returned %T (%v), want *mail.TransportError", err, err)
	}
	if !errors.Is(err, mail.ErrTransport) || !errors.Is(err, mail.ErrMail) {
		t.Errorf("a TransportError must match ErrTransport and ErrMail: %v", err)
	}
	if errors.Is(err, mail.ErrInvalid) {
		t.Errorf("a TransportError must not match ErrInvalid: %v", err)
	}
	return transport
}

// rawServer accepts exactly one connection, records the bytes of the request head and its body
// exactly as they came off the socket (so header-name case is observable, which net/http on the
// server side hides by canonicalising), and answers 200.
func rawServer(t *testing.T) (baseURL string, head <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	received := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		var raw strings.Builder
		length := 0
		for {
			line, err := reader.ReadString('\n')
			raw.WriteString(line)
			if err != nil || line == "\r\n" {
				break
			}
			if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(name, "content-length") {
				length, _ = strconv.Atoi(strings.TrimSpace(value))
			}
		}
		body := make([]byte, length)
		_, _ = io.ReadFull(reader, body)
		raw.Write(body)
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}")
		received <- raw.String()
	}()
	return "http://" + listener.Addr().String(), received
}

func TestMailer(t *testing.T) {
	t.Run("plainSendPostsTheDocumentedBody", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}))

		request := s.onlyRequest(t)
		if request.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", request.Method)
		}
		if request.Path != emailsPath {
			t.Errorf("path = %q, want %q", request.Path, emailsPath)
		}
		if request.RawQuery != "" {
			t.Errorf("query = %q, want none", request.RawQuery)
		}
		if got := request.Header.Get("authorization"); got != "Bearer test-api-key" {
			t.Errorf("authorization = %q, want Bearer test-api-key", got)
		}
		if got := request.Header.Get("content-type"); got != "application/json" {
			t.Errorf("content-type = %q, want application/json", got)
		}
		if got := request.Header.Get("accept"); got != "application/json" {
			t.Errorf("accept = %q, want application/json", got)
		}
		if got := request.Header.Get("api-key"); got != "" {
			t.Errorf("api-key = %q, Resend authenticates with a bearer token alone", got)
		}
		want := `{"from":"sender@example.com",` +
			`"to":["to@example.com"],` +
			`"subject":"Hi",` +
			`"text":"Body text"}`
		if request.Body != want {
			t.Errorf("body = %s\nwant   %s", request.Body, want)
		}
	})

	t.Run("headerNamesAreWrittenLowerCaseOnTheWire", func(t *testing.T) {
		baseURL, head := rawServer(t)
		config := mustConfig(t, "test-api-key", "sender@example.com",
			resend.WithBaseURL(baseURL), resend.WithTimeout(5*time.Second))
		mailer := newMailer(t, config, welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, nil))

		raw := <-head
		for _, want := range []string{
			"POST /emails HTTP/1.1\r\n",
			"\r\nauthorization: Bearer test-api-key\r\n",
			"\r\ncontent-type: application/json\r\n",
			"\r\naccept: application/json\r\n",
		} {
			if !strings.Contains(raw, want) {
				t.Errorf("the request on the wire lacks %q:\n%s", want, raw)
			}
		}
		for _, canonical := range []string{"\r\nAuthorization:", "\r\nContent-Type:", "\r\nAccept:"} {
			if strings.Contains(raw, canonical) {
				t.Errorf("the request on the wire carries the canonicalised %q:\n%s", canonical, raw)
			}
		}
	})

	t.Run("aConfigSenderNameAppearsInTheFromField", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t, resend.WithSenderName("Acme Team")),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}))

		want := `{"from":"Acme Team <sender@example.com>",` +
			`"to":["to@example.com"],` +
			`"subject":"Hi",` +
			`"text":"Body text"}`
		if got := s.onlyRequest(t).Body; got != want {
			t.Errorf("body = %s\nwant   %s", got, want)
		}
	})

	t.Run("a mail's own sender replaces the configured sender and name entirely", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t, resend.WithSenderName("Acme Team")),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}).
			WithSender(mailtest.Sender(t, "org@example.com", "Org d.o.o.")))

		want := `{"from":"Org d.o.o. <org@example.com>",` +
			`"to":["to@example.com"],` +
			`"subject":"Hi",` +
			`"text":"Body text"}`
		if got := s.onlyRequest(t).Body; got != want {
			t.Errorf("body = %s\nwant   %s", got, want)
		}
	})

	t.Run("aSenderWithoutANameSendsTheBareAddress", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t, resend.WithSenderName("Acme Team")),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}).
			WithSender(mailtest.Sender(t, "org@example.com", "")))

		if got, prefix := s.onlyRequest(t).Body, `{"from":"org@example.com",`; !strings.HasPrefix(got, prefix) {
			t.Errorf("body = %s\nwant prefix %s", got, prefix)
		}
	})

	t.Run("a display name carrying an RFC 5322 special is quoted, its own quotes escaped first", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}).
			WithSender(mailtest.Sender(t, "org@example.com", "Org, d.o.o.")))

		want := `{"from":"\"Org, d.o.o.\" <org@example.com>",` +
			`"to":["to@example.com"],` +
			`"subject":"Hi",` +
			`"text":"Body text"}`
		if got := s.onlyRequest(t).Body; got != want {
			t.Errorf("body = %s\nwant   %s", got, want)
		}
	})

	t.Run("everyRFC5322SpecialInADisplayNameIsQuoted", func(t *testing.T) {
		for _, special := range []string{"(", ")", "<", ">", "[", "]", ":", ";", "@", ",", "\\", "\""} {
			t.Run(special, func(t *testing.T) {
				s := newStub(t)
				mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

				send(t, mailer, welcomeMail(t, map[string]string{}).
					WithSender(mailtest.Sender(t, "org@example.com", "A"+special+"B")))

				var body struct {
					From string `json:"from"`
				}
				if err := json.Unmarshal([]byte(s.onlyRequest(t).Body), &body); err != nil {
					t.Fatalf("the body is not JSON: %v", err)
				}
				escaped := special
				if special == "\\" || special == "\"" {
					escaped = "\\" + special
				}
				if want := `"A` + escaped + `B" <org@example.com>`; body.From != want {
					t.Errorf("from = %s, want %s", body.From, want)
				}
			})
		}
	})

	t.Run("aNonAsciiDisplayNameIsWrittenAsUtf8Unquoted", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t, resend.WithSenderName("Друштво Акме")),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}))

		want := `{"from":"Друштво Акме <sender@example.com>",`
		if got := s.onlyRequest(t).Body; !strings.HasPrefix(got, want) {
			t.Errorf("body = %s\nwant prefix %s", got, want)
		}
	})

	t.Run("aConfigLevelReplyToIsSentWhenTheMailHasNone", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t, resend.WithReplyTo("support@example.com")),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}))

		want := `{"from":"sender@example.com",` +
			`"to":["to@example.com"],` +
			`"reply_to":"support@example.com",` +
			`"subject":"Hi",` +
			`"text":"Body text"}`
		if got := s.onlyRequest(t).Body; got != want {
			t.Errorf("body = %s\nwant   %s", got, want)
		}
	})

	t.Run("theMailsOwnReplyToOverridesTheConfigs", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t, resend.WithReplyTo("support@example.com")),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, mailtest.WithReplyTo(t, welcomeMail(t, map[string]string{}), "personal@example.com"))

		want := `{"from":"sender@example.com",` +
			`"to":["to@example.com"],` +
			`"reply_to":"personal@example.com",` +
			`"subject":"Hi",` +
			`"text":"Body text"}`
		if got := s.onlyRequest(t).Body; got != want {
			t.Errorf("body = %s\nwant   %s", got, want)
		}
	})

	t.Run("a template with an HTML body sends html beside text", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t),
			welcomeRenderer(t, mailtest.HTMLTemplate(t, "Hi", "Body text", "<p>Body {{who}}</p>")))

		send(t, mailer, welcomeMail(t, map[string]string{"who": "<b>you</b>"}))

		want := `{"from":"sender@example.com",` +
			`"to":["to@example.com"],` +
			`"subject":"Hi",` +
			`"text":"Body text",` +
			`"html":"<p>Body &lt;b&gt;you&lt;/b&gt;</p>"}`
		if got := s.onlyRequest(t).Body; got != want {
			t.Errorf("body = %s\nwant   %s", got, want)
		}
	})

	t.Run("no HTML body means no html key at all — an empty one would be a blank mail", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}))

		if got := s.onlyRequest(t).Body; strings.Contains(got, `"html"`) {
			t.Errorf("body mentions html: %s", got)
		}
	})

	t.Run("an attachment is Resend's `attachments` array: a filename and base64 content, no media type", func(t *testing.T) {
		s := newStub(t)
		pdf := []byte("%PDF-1.7 body")
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}).
			WithAttachments([]mail.Attachment{mailtest.Attachment(t, "invoice.pdf", "application/pdf", pdf)}))

		want := `{"from":"sender@example.com",` +
			`"to":["to@example.com"],` +
			`"subject":"Hi",` +
			`"text":"Body text",` +
			`"attachments":[{"filename":"invoice.pdf","content":"` + base64.StdEncoding.EncodeToString(pdf) + `"}]}`
		got := s.onlyRequest(t).Body
		if got != want {
			t.Errorf("body = %s\nwant   %s", got, want)
		}
		if strings.Contains(got, "application/pdf") {
			t.Errorf("the media type must not reach Resend's wire: %s", got)
		}
	})

	t.Run("twoAttachmentsAreSentInOrderAsOneArray", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}).WithAttachments([]mail.Attachment{
			mailtest.Attachment(t, "one.pdf", "application/pdf", []byte{1}),
			mailtest.Attachment(t, "two.csv", "text/csv", []byte{2}),
		}))

		var body struct {
			Attachments []struct {
				Filename string `json:"filename"`
				Content  string `json:"content"`
			} `json:"attachments"`
		}
		if err := json.Unmarshal([]byte(s.onlyRequest(t).Body), &body); err != nil {
			t.Fatalf("the body is not JSON: %v", err)
		}
		if len(body.Attachments) != 2 {
			t.Fatalf("attachments has %d entries, want 2", len(body.Attachments))
		}
		if body.Attachments[0].Filename != "one.pdf" {
			t.Errorf("attachments[0].filename = %q, want one.pdf", body.Attachments[0].Filename)
		}
		if body.Attachments[1].Filename != "two.csv" {
			t.Errorf("attachments[1].filename = %q, want two.csv", body.Attachments[1].Filename)
		}
		for i, want := range [][]byte{{1}, {2}} {
			got, err := base64.StdEncoding.DecodeString(body.Attachments[i].Content)
			if err != nil || string(got) != string(want) {
				t.Errorf("attachments[%d].content decodes to %v (%v), want %v", i, got, err, want)
			}
		}
	})

	t.Run("no attachments means no `attachments` key", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		send(t, mailer, welcomeMail(t, map[string]string{}))

		if got := s.onlyRequest(t).Body; strings.Contains(got, "attachments") {
			t.Errorf("body mentions attachments: %s", got)
		}
	})

	t.Run("cyrillicAndAQuoteSurviveEscapingAndUtf8", func(t *testing.T) {
		s := newStub(t)
		// Reads "Zdravo, "Acme"!" -- Cyrillic plus an embedded double quote in one value, proving
		// both RFC 8259 escaping and that the body reaches the wire as UTF-8, not Latin-1 or ASCII.
		cyrillicWithQuote := "Здраво, \"Акме\"!"
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "{{greeting}}")))

		send(t, mailer, welcomeMail(t, map[string]string{"greeting": cyrillicWithQuote}))

		raw := s.onlyRequest(t).Body
		var body struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("the body is not JSON: %v\n%s", err, raw)
		}
		if body.Text != cyrillicWithQuote {
			t.Errorf("text = %q, want %q", body.Text, cyrillicWithQuote)
		}
		if want := `"text":"Здраво, \"Акме\"!"`; !strings.Contains(raw, want) {
			t.Errorf("body = %s\nwant it to contain %s (Cyrillic written literally as UTF-8)", raw, want)
		}
	})

	t.Run("aNonSuccessStatusBecomesATransportErrorCarryingIt", func(t *testing.T) {
		for _, status := range []int{400, 401, 422, 429, 500} {
			t.Run(strconv.Itoa(status), func(t *testing.T) {
				s := newStub(t)
				errorBody := `{"name":"validation_error","message":"Resend said no"}`
				s.stubStatus(status, errorBody)
				mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

				err := mailer.Send(context.Background(), welcomeMail(t, map[string]string{}))

				transport := requireTransportError(t, err)
				if code, ok := transport.StatusCode(); !ok || code != status {
					t.Errorf("StatusCode() = %d, %v; want %d, true", code, ok, status)
				}
				message := err.Error()
				if !strings.Contains(message, strconv.Itoa(status)) || !strings.Contains(message, errorBody) {
					t.Errorf("message %q must contain the status and %q", message, errorBody)
				}
				if want := "Resend answered " + strconv.Itoa(status) + ": " + errorBody; message != want {
					t.Errorf("message = %q, want %q", message, want)
				}
			})
		}
	})

	t.Run("anOverLongErrorBodyIsTruncatedToFiveHundredCharacters", func(t *testing.T) {
		s := newStub(t)
		s.stubStatus(400, strings.Repeat("x", 600))
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		err := mailer.Send(context.Background(), welcomeMail(t, map[string]string{}))

		requireTransportError(t, err)
		if want := "Resend answered 400: " + strings.Repeat("x", 500); err.Error() != want {
			t.Errorf("message = %q (%d characters), want %q", err.Error(), len(err.Error()), want)
		}
	})

	t.Run("aConnectionFailureBecomesATransportErrorWithACause", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		deadAddress := listener.Addr().String()
		if err := listener.Close(); err != nil {
			t.Fatalf("close: %v", err)
		}
		config := mustConfig(t, "test-api-key", "sender@example.com",
			resend.WithBaseURL("http://"+deadAddress), resend.WithTimeout(500*time.Millisecond))
		mailer := newMailer(t, config, welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

		err = mailer.Send(context.Background(), welcomeMail(t, map[string]string{}))

		transport := requireTransportError(t, err)
		cause := errors.Unwrap(transport)
		if cause == nil {
			t.Fatal("the TransportError has no cause")
		}
		var network net.Error
		if !errors.As(cause, &network) {
			t.Errorf("cause is %T (%v), want a net.Error (Java: IOException)", cause, cause)
		}
		if code, ok := transport.StatusCode(); ok {
			t.Errorf("StatusCode() = %d, true; an unreachable server has no status", code)
		}
		if !strings.HasPrefix(err.Error(), "Resend request to http://"+deadAddress+"/emails failed: ") {
			t.Errorf("message = %q", err.Error())
		}
	})

	t.Run("aTemplateFailureNeverReachesTheNetwork", func(t *testing.T) {
		s := newStub(t)
		renderer := mailtest.Renderer(t, mailtest.Empty())
		mailer := newMailer(t, s.config(t), renderer)

		err := mailer.Send(context.Background(),
			mailtest.MailTo(t, "to@example.com", "missing", "en", map[string]string{}))

		if !errors.Is(err, mail.ErrTemplateNotFound) {
			t.Fatalf("Send returned %v, want ErrTemplateNotFound", err)
		}
		var notFound *mail.TemplateNotFoundError
		if !errors.As(err, &notFound) || notFound.TemplateID != "missing" || notFound.Locale != "en" {
			t.Errorf("errors.As gave %+v", notFound)
		}
		if requests := s.all(); len(requests) != 0 {
			t.Errorf("Resend saw %d requests, want none: %+v", len(requests), requests)
		}
	})

	t.Run("aRenderingFailureNeverReachesTheNetwork", func(t *testing.T) {
		for name, tc := range map[string]struct {
			template  mail.MailTemplate
			variables map[string]string
			variable  string
		}{
			"a placeholder without a variable": {mailtest.Template(t, "Hi {{name}}", "Body"), map[string]string{}, "name"},
			"a placeholder in the body":        {mailtest.Template(t, "Hi", "Body {{name}}"), map[string]string{}, "name"},
			"a placeholder in the HTML body":   {mailtest.HTMLTemplate(t, "Hi", "Body", "<p>{{name}}</p>"), map[string]string{}, "name"},
			"a line break in a substituted subject": {
				mailtest.Template(t, "Hi {{name}}", "Body"), map[string]string{"name": "a\r\nBcc: x@example.com"}, "",
			},
		} {
			t.Run(name, func(t *testing.T) {
				s := newStub(t)
				mailer := newMailer(t, s.config(t), welcomeRenderer(t, tc.template))

				err := mailer.Send(context.Background(), welcomeMail(t, tc.variables))

				var rendering *mail.TemplateRenderingError
				if !errors.As(err, &rendering) || !errors.Is(err, mail.ErrTemplateRendering) {
					t.Fatalf("Send returned %v, want a TemplateRenderingError", err)
				}
				if got, _ := rendering.Variable(); got != tc.variable {
					t.Errorf("Variable() = %q, want %q", got, tc.variable)
				}
				if requests := s.all(); len(requests) != 0 {
					t.Errorf("Resend saw %d requests, want none: %+v", len(requests), requests)
				}
			})
		}
	})

	t.Run("aThreeHundredAnswerIsARefusalAndIsNeverFollowed", func(t *testing.T) {
		for _, status := range []int{301, 302, 303, 307, 308} {
			t.Run(strconv.Itoa(status), func(t *testing.T) {
				target := newStub(t)
				s := newStub(t)
				s.stubRedirect(status, target.server.URL+"/emails")
				mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

				err := mailer.Send(context.Background(), welcomeMail(t, map[string]string{}))

				transport := requireTransportError(t, err)
				if code, ok := transport.StatusCode(); !ok || code != status {
					t.Errorf("StatusCode() = %d, %v; want %d, true", code, ok, status)
				}
				if !strings.HasPrefix(err.Error(), "Resend answered "+strconv.Itoa(status)+": ") {
					t.Errorf("message = %q", err.Error())
				}
				if requests := target.all(); len(requests) != 0 {
					t.Errorf("the redirect target received %d requests, want none (the bearer token would have been replayed): %+v",
						len(requests), requests)
				}
				if requests := s.all(); len(requests) != 1 {
					t.Errorf("the stub saw %d requests, want 1", len(requests))
				}
			})
		}
	})

	t.Run("aCustomHTTPClientIsUsed", func(t *testing.T) {
		s := newStub(t)
		var calls atomic.Int32
		client := &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			r.Header.Set("X-Proxy-Hop", "yes")
			return http.DefaultTransport.RoundTrip(r)
		})}
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")),
			resend.WithHTTPClient(client))

		send(t, mailer, welcomeMail(t, map[string]string{}))

		if got := calls.Load(); got != 1 {
			t.Errorf("the custom client's transport was called %d times, want 1", got)
		}
		request := s.onlyRequest(t)
		if got := request.Header.Get("X-Proxy-Hop"); got != "yes" {
			t.Errorf("X-Proxy-Hop = %q, want yes", got)
		}
		if got := request.Header.Get("authorization"); got != "Bearer test-api-key" {
			t.Errorf("authorization = %q, want Bearer test-api-key", got)
		}
	})

	t.Run("aCustomHTTPClientFailureBecomesATransportErrorWithItsCause", func(t *testing.T) {
		boom := errors.New("proxy refused")
		client := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return nil, boom
		})}
		mailer := newMailer(t, mustConfig(t, "key", "sender@example.com"),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")), resend.WithHTTPClient(client))

		err := mailer.Send(context.Background(), welcomeMail(t, map[string]string{}))

		requireTransportError(t, err)
		if !errors.Is(err, boom) {
			t.Errorf("errors.Is(err, cause) = false for %v", err)
		}
	})

	// Java: the Thread interrupt becomes a cancelled context.
	t.Run("aCancelledContextBecomesATransportErrorAndKeepsItsCause", func(t *testing.T) {
		t.Run("cancelled before Send", func(t *testing.T) {
			s := newStub(t)
			mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			err := mailer.Send(ctx, welcomeMail(t, map[string]string{}))

			requireTransportError(t, err)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("errors.Is(err, context.Canceled) = false for %v", err)
			}
			if want := "interrupted while waiting for Resend to respond"; err.Error() != want {
				t.Errorf("message = %q, want %q", err.Error(), want)
			}
			if requests := s.all(); len(requests) != 0 {
				t.Errorf("Resend saw %d requests, want none", len(requests))
			}
		})

		t.Run("cancelled while waiting for the answer", func(t *testing.T) {
			s := newStub(t)
			s.stubDelay(30 * time.Second)
			mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				<-s.arrived
				cancel()
			}()

			err := mailer.Send(ctx, welcomeMail(t, map[string]string{}))

			requireTransportError(t, err)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("errors.Is(err, context.Canceled) = false for %v", err)
			}
			if want := "interrupted while waiting for Resend to respond"; err.Error() != want {
				t.Errorf("message = %q, want %q", err.Error(), want)
			}
		})
	})

	t.Run("aSlowAnswerPastTheConfiguredTimeoutBecomesATransportError", func(t *testing.T) {
		s := newStub(t)
		s.stubDelay(30 * time.Second)
		mailer := newMailer(t, s.config(t, resend.WithTimeout(200*time.Millisecond)),
			welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))
		started := time.Now()

		err := mailer.Send(context.Background(), welcomeMail(t, map[string]string{}))

		transport := requireTransportError(t, err)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("errors.Is(err, context.DeadlineExceeded) = false for %v", err)
		}
		if code, ok := transport.StatusCode(); ok {
			t.Errorf("StatusCode() = %d, true; a timeout has no status", code)
		}
		if elapsed := time.Since(started); elapsed > 10*time.Second {
			t.Errorf("Send took %v, the timeout was 200ms", elapsed)
		}
		if strings.Contains(err.Error(), "interrupted") {
			t.Errorf("a timeout is not an interrupt: %q", err.Error())
		}
	})

	t.Run("aSuccessAnswerBodyIsIgnored", func(t *testing.T) {
		for _, status := range []int{200, 201, 202, 204} {
			t.Run(strconv.Itoa(status), func(t *testing.T) {
				s := newStub(t)
				s.stubStatus(status, "")
				mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text")))

				send(t, mailer, welcomeMail(t, map[string]string{}))

				s.onlyRequest(t)
			})
		}
	})

	t.Run("aMailerIsSafeForConcurrentUse", func(t *testing.T) {
		s := newStub(t)
		mailer := newMailer(t, s.config(t), welcomeRenderer(t, mailtest.Template(t, "Hi {{n}}", "Body")))
		const sends = 8
		var wg sync.WaitGroup
		errs := make(chan error, sends)
		for i := range sends {
			wg.Go(func() {
				errs <- mailer.Send(context.Background(), welcomeMail(t, map[string]string{"n": strconv.Itoa(i)}))
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Errorf("Send: %v", err)
			}
		}
		if got := len(s.all()); got != sends {
			t.Errorf("Resend saw %d requests, want %d", got, sends)
		}
	})
}

func TestNewMailer(t *testing.T) {
	renderer := welcomeRenderer(t, mailtest.Template(t, "Hi", "Body text"))

	t.Run("the zero Config is refused", func(t *testing.T) {
		mailer, err := resend.NewMailer(resend.Config{}, renderer)

		if !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("err = %v, want ErrInvalid", err)
		}
		if mailer != nil {
			t.Errorf("a refusal returned a mailer")
		}
	})

	t.Run("a nil renderer is refused", func(t *testing.T) {
		mailer, err := resend.NewMailer(mustConfig(t, "key", "sender@example.com"), nil)

		if !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("err = %v, want ErrInvalid", err)
		}
		if mailer != nil {
			t.Errorf("a refusal returned a mailer")
		}
	})

	t.Run("a Mailer is a mail.Mailer", func(t *testing.T) {
		var _ mail.Mailer = (*resend.Mailer)(nil)
	})
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
