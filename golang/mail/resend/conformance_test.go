package resend_test

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/resend"
)

// TestConformance sends every "resend" case of the shared fixture, which the Java library answered
// byte for byte, to a stub and requires the body it receives to equal expectedBody exactly.
func TestConformance(t *testing.T) {
	cases := mailtest.LoadConformance(t).Resend
	if len(cases) == 0 {
		t.Fatal("the conformance fixture has no resend cases")
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			s := newStub(t)
			config := mustConfig(t, tc.Config.APIKey, tc.Config.SenderEmail,
				resend.WithBaseURL(s.server.URL),
				resend.WithTimeout(5*time.Second),
				resend.WithSenderName(tc.Config.SenderName),
				resend.WithReplyTo(tc.Config.ReplyTo))

			msg := mailtest.MailTo(t, tc.Mail.Recipient, "case", tc.Mail.Locale, tc.Mail.Variables)
			if tc.Mail.ReplyTo != "" {
				msg = mailtest.WithReplyTo(t, msg, tc.Mail.ReplyTo)
			}
			if tc.Mail.Sender != nil {
				msg = msg.WithSender(mailtest.Sender(t, tc.Mail.Sender.Email, tc.Mail.Sender.Name))
			}
			if len(tc.Mail.Attachments) > 0 {
				attachments := make([]mail.Attachment, 0, len(tc.Mail.Attachments))
				for _, a := range tc.Mail.Attachments {
					content, err := base64.StdEncoding.DecodeString(a.ContentBase64)
					if err != nil {
						t.Fatalf("attachment %q: bad base64 in the fixture: %v", a.Filename, err)
					}
					attachments = append(attachments, mailtest.Attachment(t, a.Filename, a.ContentType, content))
				}
				msg = msg.WithAttachments(attachments)
			}
			if len(tc.Mail.Headers) > 0 {
				msg = mailtest.WithHeaders(t, msg, tc.Mail.Headers)
			}
			renderer := mailtest.RendererFor(t, "case", msg.Locale(), tc.Template.Build(t))
			mailer := newMailer(t, config, renderer)

			send(t, mailer, msg)

			request := s.onlyRequest(t)
			if request.Path != emailsPath {
				t.Errorf("path = %q, want %q", request.Path, emailsPath)
			}
			if got, want := request.Header.Get("authorization"), "Bearer "+tc.Config.APIKey; got != want {
				t.Errorf("authorization = %q, want %q", got, want)
			}
			if request.Body != tc.ExpectedBody {
				t.Errorf("body mismatch\n got: %s\nwant: %s", request.Body, tc.ExpectedBody)
			}
		})
	}
}
