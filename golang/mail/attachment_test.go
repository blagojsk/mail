package mail_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
)

var attachmentTestContent = []byte("%PDF-1.7 bytes")

func attachmentNamed(filename string) (mail.Attachment, error) {
	return mail.NewAttachment(filename, "application/pdf", attachmentTestContent)
}

// attachmentRefused fails the test unless err is an ErrInvalid refusal naming field whose message
// contains want.
func attachmentRefused(t *testing.T, err error, field, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected a refusal containing %q, got none", want)
	}
	if !errors.Is(err, mail.ErrInvalid) {
		t.Fatalf("expected errors.Is(err, ErrInvalid), got %T: %v", err, err)
	}
	if errors.Is(err, mail.ErrMail) {
		t.Errorf("a construction refusal must not be an ErrMail: %v", err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("message %q does not contain %q", err.Error(), want)
	}
	var invalid *mail.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected errors.As to *InvalidError, got %T", err)
	}
	if invalid.Field != field {
		t.Errorf("Field = %q, want %q", invalid.Field, field)
	}
}

func TestAttachmentFilename(t *testing.T) {
	// nullIsRejected: not ported, Go strings have no null.

	t.Run("blankIsRejected", func(t *testing.T) {
		for _, filename := range []string{"", "   "} {
			t.Run(fmt.Sprintf("%q", filename), func(t *testing.T) {
				_, err := attachmentNamed(filename)
				attachmentRefused(t, err, "filename", "filename")
			})
		}
	})

	t.Run("a line break would end the MIME header carrying the filename, so it is refused", func(t *testing.T) {
		for _, filename := range []string{"in\nvoice.pdf", "in\rvoice.pdf", "invoice.pdf\r\nX-Evil: yes"} {
			t.Run(fmt.Sprintf("%q", filename), func(t *testing.T) {
				_, err := attachmentNamed(filename)
				attachmentRefused(t, err, "filename", "line break")
			})
		}
	})

	t.Run("pathSeparatorsAreRejected", func(t *testing.T) {
		for _, filename := range []string{"../../etc/passwd", "dir/invoice.pdf", `dir\invoice.pdf`} {
			t.Run(fmt.Sprintf("%q", filename), func(t *testing.T) {
				_, err := attachmentNamed(filename)
				attachmentRefused(t, err, "filename", "path separator")
			})
		}
	})

	t.Run("overTwoHundredAndFiftyFiveCharactersIsRejected", func(t *testing.T) {
		_, err := attachmentNamed(strings.Repeat("x", 256))
		attachmentRefused(t, err, "filename", "255")
	})

	t.Run("exactlyTwoHundredAndFiftyFiveCharactersIsAccepted", func(t *testing.T) {
		a, err := attachmentNamed(strings.Repeat("x", 255))
		if err != nil {
			t.Fatal(err)
		}
		if got := len(a.Filename()); got != 255 {
			t.Errorf("len(Filename()) = %d, want 255", got)
		}
	})

	t.Run("aNonAsciiFilenameIsAccepted", func(t *testing.T) {
		a, err := attachmentNamed("фактура.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if a.Filename() != "фактура.pdf" {
			t.Errorf("Filename() = %q", a.Filename())
		}
	})

	t.Run("the limit counts characters, not bytes", func(t *testing.T) {
		if _, err := attachmentNamed(strings.Repeat("ф", 255)); err != nil {
			t.Errorf("255 Cyrillic characters (510 bytes) must be accepted: %v", err)
		}
		_, err := attachmentNamed(strings.Repeat("ф", 256))
		attachmentRefused(t, err, "filename", "255")
	})
}

func TestAttachmentContentType(t *testing.T) {
	// nullIsRejected: not ported, Go strings have no null.

	t.Run("blankIsRejected", func(t *testing.T) {
		for _, contentType := range []string{"", "   "} {
			t.Run(fmt.Sprintf("%q", contentType), func(t *testing.T) {
				_, err := mail.NewAttachment("invoice.pdf", contentType, attachmentTestContent)
				attachmentRefused(t, err, "contentType", "contentType")
			})
		}
	})

	t.Run("lineBreaksAreRejected", func(t *testing.T) {
		for _, contentType := range []string{"application/\npdf", "application/pdf\r"} {
			t.Run(fmt.Sprintf("%q", contentType), func(t *testing.T) {
				_, err := mail.NewAttachment("invoice.pdf", contentType, attachmentTestContent)
				attachmentRefused(t, err, "contentType", "line break")
			})
		}
	})

	t.Run("aParameterisedTypeIsAccepted", func(t *testing.T) {
		a, err := mail.NewAttachment("data.csv", "text/csv; charset=UTF-8", attachmentTestContent)
		if err != nil {
			t.Fatal(err)
		}
		if a.ContentType() != "text/csv; charset=UTF-8" {
			t.Errorf("ContentType() = %q", a.ContentType())
		}
	})
}

func TestAttachmentContent(t *testing.T) {
	t.Run("nullIsRejected (a nil slice is the Go null)", func(t *testing.T) {
		_, err := mail.NewAttachment("invoice.pdf", "application/pdf", nil)
		attachmentRefused(t, err, "content", "content")
	})

	t.Run("an empty attachment is a bug rather than a file, and is refused", func(t *testing.T) {
		_, err := mail.NewAttachment("invoice.pdf", "application/pdf", []byte{})
		attachmentRefused(t, err, "content", "empty")
	})

	t.Run("the array is copied in, so mutating the caller's copy afterwards changes nothing", func(t *testing.T) {
		source := []byte{1, 2, 3}
		a, err := mail.NewAttachment("f.bin", "application/octet-stream", source)
		if err != nil {
			t.Fatal(err)
		}

		source[0] = 99

		if got := a.Content(); !bytes.Equal(got, []byte{1, 2, 3}) {
			t.Errorf("Content() = %v, want [1 2 3]", got)
		}
	})

	t.Run("the array is copied out, so a caller cannot reach in and change what is sent", func(t *testing.T) {
		a, err := mail.NewAttachment("f.bin", "application/octet-stream", []byte{1, 2, 3})
		if err != nil {
			t.Fatal(err)
		}

		a.Content()[0] = 99

		if got := a.Content(); !bytes.Equal(got, []byte{1, 2, 3}) {
			t.Errorf("Content() = %v, want [1 2 3]", got)
		}
	})

	t.Run("sizeIsTheByteCount", func(t *testing.T) {
		a, err := attachmentNamed("invoice.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if a.Size() != len(attachmentTestContent) {
			t.Errorf("Size() = %d, want %d", a.Size(), len(attachmentTestContent))
		}
	})
}

func TestAttachmentValueSemantics(t *testing.T) {
	build := func(t *testing.T, filename, contentType string, content ...byte) mail.Attachment {
		t.Helper()
		a, err := mail.NewAttachment(filename, contentType, content)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}

	t.Run("two attachments carrying the same bytes are equal", func(t *testing.T) {
		one := build(t, "f.bin", "application/pdf", 1, 2)
		same := build(t, "f.bin", "application/pdf", 1, 2)
		otherBytes := build(t, "f.bin", "application/pdf", 1, 3)
		otherName := build(t, "g.bin", "application/pdf", 1, 2)
		otherType := build(t, "f.bin", "text/plain", 1, 2)

		if !one.Equal(same) || !same.Equal(one) {
			t.Error("same bytes, name and type must be equal, in both directions")
		}
		for name, other := range map[string]mail.Attachment{
			"other bytes": otherBytes, "other name": otherName, "other type": otherType,
		} {
			if one.Equal(other) {
				t.Errorf("%s must not be equal", name)
			}
		}
		if !one.Equal(one) {
			t.Error("an attachment must equal itself")
		}
	})

	t.Run("an attachment is not equal to the zero value", func(t *testing.T) {
		if build(t, "f.bin", "application/pdf", 1).Equal(mail.Attachment{}) {
			t.Error("must not equal the zero Attachment")
		}
	})

	t.Run("toString reports the size and never the bytes", func(t *testing.T) {
		a := build(t, "invoice.pdf", "application/pdf", []byte("SECRET")...)

		got := a.String()
		for _, want := range []string{"invoice.pdf", "application/pdf", "6 bytes"} {
			if !strings.Contains(got, want) {
				t.Errorf("String() = %q, missing %q", got, want)
			}
		}
		if strings.Contains(got, "SECRET") {
			t.Errorf("String() = %q leaks the content", got)
		}
	})

	t.Run("no formatting verb prints the bytes either", func(t *testing.T) {
		a := build(t, "invoice.pdf", "application/pdf", []byte("SECRET")...)
		for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
			if got := fmt.Sprintf(format, a); strings.Contains(got, "SECRET") {
				t.Errorf("Sprintf(%q) = %q leaks the content", format, got)
			}
		}
		if got := fmt.Sprintf("%#v", a); !strings.Contains(got, "6 bytes") {
			t.Errorf("%%#v = %q, want the size", got)
		}
	})
}
