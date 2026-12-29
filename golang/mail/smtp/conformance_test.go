package smtp_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/smtp"
)

// TestConformance sends every "smtp" case of the shared fixture to a server and requires the DATA it
// receives, with the Message-ID, the Date and the multipart boundaries normalised, to equal expectedData
// line for line. The Java library answers the same cases with the same lines.
func TestConformance(t *testing.T) {
	cases := mailtest.LoadConformance(t).SMTP
	if len(cases) == 0 {
		t.Fatal("the conformance fixture has no smtp cases")
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			server := newServer(t)
			options := []smtp.Option{smtp.WithStartTLS(false), smtp.WithReplyTo(tc.Config.ReplyTo)}
			cfg := newConfig(t, server.Host, server.Port, tc.Config.From, options...)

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
			mailer, err := smtp.NewMailer(cfg, renderer)
			if err != nil {
				t.Fatalf("NewMailer: %v", err)
			}
			if err := mailer.Send(context.Background(), msg); err != nil {
				t.Fatalf("Send: %v", err)
			}

			deliveries := server.Deliveries()
			if len(deliveries) != 1 {
				t.Fatalf("deliveries = %d, want 1", len(deliveries))
			}
			got := mailtest.NormaliseData(string(deliveries[0].Data))
			if !slices.Equal(got, tc.ExpectedData) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(tc.ExpectedData, "", "  ")
				t.Errorf("DATA mismatch\n got: %s\nwant: %s", gotJSON, wantJSON)
			}
		})
	}
}
