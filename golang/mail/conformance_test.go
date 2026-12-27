package mail_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

// The shared fixture, testdata/conformance.json, which the Java and the Go library both
// answer. Only the public API is used here.

func TestConformanceLanguageTags(t *testing.T) {
	for _, tc := range mailtest.LoadConformance(t).LanguageTags {
		t.Run(tc.Input, func(t *testing.T) {
			m, err := mail.NewMail("recipient@example.com", tc.Input, "welcome", nil)
			if tc.Expected == nil {
				if !errors.Is(err, mail.ErrInvalid) {
					t.Fatalf("NewMail(locale %q) = %v, want an ErrInvalid refusal", tc.Input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewMail(locale %q): %v", tc.Input, err)
			}
			if m.Locale() != *tc.Expected {
				t.Errorf("Locale() = %q, want %q", m.Locale(), *tc.Expected)
			}
		})
	}
}

func TestConformanceRender(t *testing.T) {
	for _, tc := range mailtest.LoadConformance(t).Render {
		t.Run(tc.Name, func(t *testing.T) {
			template := tc.Template.Build(t)
			renderer := mailtest.RendererFor(t, "template", "en", template)
			m := mailtest.Mail(t, "template", "en", tc.Variables)

			rendered, err := renderer.Render(m)

			if tc.Refusal != nil {
				if err == nil {
					t.Fatalf("Render = %v, want a %q refusal", rendered, tc.Refusal.Type)
				}
				if !errors.Is(err, mail.ErrMail) {
					t.Errorf("a refusal must match ErrMail, got %v", err)
				}
				switch tc.Refusal.Type {
				case "rendering":
					var rendering *mail.TemplateRenderingError
					if !errors.As(err, &rendering) {
						t.Fatalf("got %T (%v), want *TemplateRenderingError", err, err)
					}
					name, ok := rendering.Variable()
					if tc.Refusal.Variable == nil {
						if ok {
							t.Errorf("Variable() = %q, %v; want none", name, ok)
						}
					} else if !ok || name != *tc.Refusal.Variable {
						t.Errorf("Variable() = %q, %v; want %q", name, ok, *tc.Refusal.Variable)
					}
				default:
					t.Fatalf("the fixture names an unknown refusal type %q", tc.Refusal.Type)
				}
				return
			}

			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			want := tc.Expected
			if want == nil {
				t.Fatal("the fixture case has neither expected nor refusal")
			}
			if rendered.Subject() != want.Subject {
				t.Errorf("Subject() = %q, want %q", rendered.Subject(), want.Subject)
			}
			if rendered.Body() != want.Body {
				t.Errorf("Body() = %q, want %q", rendered.Body(), want.Body)
			}
			html, hasHTML := rendered.HTMLBody()
			if want.HTMLBody == nil {
				if hasHTML || rendered.HasHTMLBody() {
					t.Errorf("HTMLBody() = %q, %v; want none", html, hasHTML)
				}
			} else if !hasHTML || html != *want.HTMLBody {
				t.Errorf("HTMLBody() = %q, %v; want %q", html, hasHTML, *want.HTMLBody)
			}
		})
	}
}

func TestConformanceRequiredVariables(t *testing.T) {
	for i, tc := range mailtest.LoadConformance(t).RequiredVariables {
		t.Run(tc.Template.Subject+"|"+tc.Template.Body, func(t *testing.T) {
			got := mail.RequiredVariables(tc.Template.Build(t))

			// As sets...
			gotSorted, wantSorted := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(tc.Expected))
			if !slices.Equal(gotSorted, wantSorted) {
				t.Errorf("case %d: RequiredVariables = %v, want the set %v", i, got, tc.Expected)
			}
			// ...and the order of first appearance, each once.
			if len(got) != len(tc.Expected) || (len(got) > 0 && !slices.Equal(got, tc.Expected)) {
				t.Errorf("case %d: RequiredVariables = %v, want %v in that order", i, got, tc.Expected)
			}
		})
	}
}

func TestConformanceHeaders(t *testing.T) {
	cases := mailtest.LoadConformance(t).Headers
	if len(cases) == 0 {
		t.Fatal("the conformance fixture has no header cases")
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			var headers []mail.Header
			var err error
			for _, field := range tc.Fields {
				var h mail.Header
				if h, err = mail.NewHeader(field.Name, field.Value); err != nil {
					break
				}
				headers = append(headers, h)
			}
			var m mail.Mail
			if err == nil {
				m, err = mailtest.Mail(t, "t", "en", nil).WithHeaders(headers)
			}
			if tc.Refused {
				if !errors.Is(err, mail.ErrInvalid) {
					t.Errorf("err = %v, want ErrInvalid", err)
				}
			} else if err != nil || !slices.Equal(m.Headers(), headers) {
				t.Errorf("headers = %v, %v; want %v", m.Headers(), err, headers)
			}
		})
	}
}
