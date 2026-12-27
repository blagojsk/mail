package smtp

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	coremail "github.com/blagojsk/mail/golang/mail"
)

// maxLineLength is the longest line SMTP allows (RFC 5321 section 4.5.3.1.6), without the CRLF. A
// body with a longer line cannot travel as 7bit.
const maxLineLength = 998

// foldAt is where a long header is folded (RFC 5322 section 2.1.1's recommended limit).
const foldAt = 76

// header is one header field, name and unfolded value.
type header struct{ name, value string }

// part is one MIME entity: its own headers (Content-Type, Content-Transfer-Encoding, ...) and its
// encoded body.
type part struct {
	headers []header
	body    []byte
}

// build writes the complete message for rendered, From and envelope included, as it is handed to
// the DATA command. Line endings are CRLF throughout.
//
// Three body shapes, and the simplest one is the one that has not changed: a plain message stays a
// single text/plain part, an HTML alternative makes it multipart/alternative, and attachments wrap
// whichever of those two it is in a multipart/mixed. Nesting rather than flattening is what keeps
// the alternative meaningful: a client choosing between the text and the HTML version must not also
// be choosing between them and a PDF.
func (m *Mailer) build(rendered coremail.RenderedMail, now time.Time) ([]byte, error) {
	from, err := m.fromHeader(rendered)
	if err != nil {
		return nil, err
	}
	recipient, err := mail.ParseAddress(rendered.Recipient())
	if err != nil {
		return nil, fmt.Errorf("recipient: %w", err)
	}

	headers := []header{
		{"From", from},
		{"To", formatAddress(recipient)},
	}
	// The message's own Reply-To is the more specific statement, since a caller who set one on this
	// particular Mail meant it for this particular message, so it wins over the config's default
	// rather than the other way round.
	replyTo := m.config.replyTo
	if rendered.HasReplyTo() {
		replyTo = rendered.ReplyTo()
	}
	if replyTo != "" {
		addresses, err := mail.ParseAddressList(replyTo)
		if err != nil {
			return nil, fmt.Errorf("reply-to: %w", err)
		}
		headers = append(headers, header{"Reply-To", formatAddressList(addresses)})
	}
	messageID, err := newMessageID(m.config.from)
	if err != nil {
		return nil, err
	}
	headers = append(headers,
		header{"Subject", encodeHeaderText(rendered.Subject())},
		header{"Message-ID", messageID},
		header{"Date", now.Format(time.RFC1123Z)},
		header{"MIME-Version", "1.0"},
	)

	body, err := writeBody(rendered)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	write := func(line string) {
		out.WriteString(line)
		out.WriteString("\r\n")
	}
	for _, h := range headers {
		write(fold(h.name, h.value))
	}
	for _, h := range rendered.Headers() {
		write(foldExtra(h.Name(), h.Value()))
	}
	for _, h := range body.headers {
		write(fold(h.name, h.value))
	}
	out.WriteString("\r\n")
	out.Write(body.body)
	return out.Bytes(), nil
}

// fromHeader is the message's own sender when it carries one, and the config's From otherwise: the
// per-message identity is the more specific statement, exactly as a per-message Reply-To is.
//
// The SMTP envelope sender stays the config's From (see [Mailer.Send]), so a bounce still comes back
// to the address the relay is configured for rather than to an organisation's own inbox. The two
// are different addresses on purpose: the header is who the mail says it is from, the envelope is
// where a failure goes.
func (m *Mailer) fromHeader(rendered coremail.RenderedMail) (string, error) {
	if sender, ok := rendered.Sender(); ok {
		return formatAddress(&mail.Address{Name: sender.Name(), Address: sender.Email()}), nil
	}
	configured, err := mail.ParseAddress(m.config.from)
	if err != nil {
		return "", fmt.Errorf("from: %w", err)
	}
	return formatAddress(configured), nil
}

func writeBody(rendered coremail.RenderedMail) (part, error) {
	if !rendered.HasAttachments() {
		return bodyPart(rendered)
	}
	body, err := bodyPart(rendered)
	if err != nil {
		return part{}, err
	}
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	if err := addPart(writer, body); err != nil {
		return part{}, err
	}
	for _, attachment := range rendered.Attachments() {
		if err := addPart(writer, attachmentPart(attachment)); err != nil {
			return part{}, err
		}
	}
	if err := writer.Close(); err != nil {
		return part{}, err
	}
	return part{
		headers: []header{{"Content-Type", "multipart/mixed; boundary=" + writer.Boundary()}},
		body:    buffer.Bytes(),
	}, nil
}

// bodyPart is the message itself: one text/plain part, or a multipart/alternative.
func bodyPart(rendered coremail.RenderedMail) (part, error) {
	html, hasHTML := rendered.HTMLBody()
	if !hasHTML {
		return textPart("plain", rendered.Body()), nil
	}
	// Text part first, HTML second. RFC 2046 orders the parts of a multipart/alternative from least
	// to most faithful and a client renders the LAST one it understands, so the order is what
	// decides which version a recipient sees: reversing it would show plain text to everyone.
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	if err := addPart(writer, textPart("plain", rendered.Body())); err != nil {
		return part{}, err
	}
	if err := addPart(writer, textPart("html", html)); err != nil {
		return part{}, err
	}
	if err := writer.Close(); err != nil {
		return part{}, err
	}
	return part{
		headers: []header{{"Content-Type", "multipart/alternative; boundary=" + writer.Boundary()}},
		body:    buffer.Bytes(),
	}, nil
}

// textPart is UTF-8 text, named explicitly on every part: this library ships Macedonian Cyrillic
// content, and a charset left to a default would not be guaranteed to represent it.
func textPart(subtype, text string) part {
	encoding, body := encodeText(text)
	return part{
		headers: []header{
			{"Content-Type", "text/" + subtype + "; charset=UTF-8"},
			{"Content-Transfer-Encoding", encoding},
		},
		body: body,
	}
}

// attachmentPart is base64 explicitly, rather than left to a choice that depends on the bytes: a
// text-typed attachment could travel as quoted-printable, which rewrites line endings. A document
// must arrive byte-identical to the one that was attached.
func attachmentPart(attachment coremail.Attachment) part {
	contentType := attachment.ContentType()
	if mediaType, params, err := mime.ParseMediaType(contentType); err == nil {
		params["name"] = attachment.Filename()
		if formatted := mime.FormatMediaType(mediaType, params); formatted != "" {
			contentType = formatted
		}
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": attachment.Filename()})
	return part{
		headers: []header{
			{"Content-Type", contentType},
			{"Content-Disposition", disposition},
			{"Content-Transfer-Encoding", "base64"},
		},
		body: wrapBase64(attachment.Content()),
	}
}

func addPart(writer *multipart.Writer, p part) error {
	header := textproto.MIMEHeader{}
	for _, h := range p.headers {
		header.Add(h.name, h.value)
	}
	w, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	_, err = w.Write(p.body)
	return err
}

// encodeText picks the transfer encoding the way the JavaMail library does, so the two languages
// put the same message on the wire: 7bit for text that is all ASCII with short lines, quoted-printable
// for text that is mostly ASCII, base64 for text that is not. Line breaks become CRLF first, as they
// are on the wire.
func encodeText(text string) (encoding string, body []byte) {
	canonical := canonicalNewlines(text)
	ascii, nonASCII, longLine := classify(canonical)
	switch {
	case nonASCII == 0 && !longLine:
		return "7bit", []byte(canonical)
	case ascii > nonASCII:
		var buffer bytes.Buffer
		writer := quotedprintable.NewWriter(&buffer)
		_, _ = writer.Write([]byte(canonical)) // a bytes.Buffer does not fail
		_ = writer.Close()
		return "quoted-printable", buffer.Bytes()
	default:
		return "base64", wrapBase64([]byte(canonical))
	}
}

func canonicalNewlines(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.ReplaceAll(text, "\n", "\r\n")
}

// classify counts the ASCII and non-ASCII bytes of text, a control character other than tab, CR and
// LF counting as non-ASCII, and reports whether any line is too long for 7bit.
func classify(text string) (ascii, nonASCII int, longLine bool) {
	line := 0
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b == '\r' || b == '\n' {
			line = 0
			ascii++
			continue
		}
		if line++; line > maxLineLength {
			longLine = true
		}
		if b >= 0x7f || (b < ' ' && b != '\t') {
			nonASCII++
		} else {
			ascii++
		}
	}
	return ascii, nonASCII, longLine
}

// wrapBase64 encodes data in base64 lines of 76 characters, CRLF-terminated.
func wrapBase64(data []byte) []byte {
	encoded := base64.StdEncoding.EncodeToString(data)
	var out bytes.Buffer
	for len(encoded) > 76 {
		out.WriteString(encoded[:76])
		out.WriteString("\r\n")
		encoded = encoded[76:]
	}
	out.WriteString(encoded)
	out.WriteString("\r\n")
	return out.Bytes()
}

// encodeHeaderText encodes unstructured header text (the subject) as RFC 2047 encoded words when it
// needs it, in B or Q form by the same ratio JavaMail uses: Q for text that is mostly ASCII, B
// otherwise. Pure Cyrillic therefore travels as B, and an English sentence with one accented word as
// Q, which a human can still read in a raw header.
func encodeHeaderText(text string) string {
	if !needsEncoding(text) {
		return text
	}
	return encodeWord(text)
}

func needsEncoding(text string) bool {
	for i := 0; i < len(text); i++ {
		if b := text[i]; b >= 0x7f || (b < ' ' && b != '\t') {
			return true
		}
	}
	return false
}

func encodeWord(text string) string {
	ascii, nonASCII := 0, 0
	for _, r := range text {
		if r >= 0x7f || (r < ' ' && r != '\t') {
			nonASCII++
		} else {
			ascii++
		}
	}
	if ascii > nonASCII {
		return mime.QEncoding.Encode("UTF-8", text)
	}
	return mime.BEncoding.Encode("UTF-8", text)
}

// formatAddress writes an address for a header: the bare address when there is no display name, and
// an RFC 5322 name-addr with one. A non-ASCII display name travels as an RFC 2047 encoded word.
func formatAddress(address *mail.Address) string {
	if address.Name == "" {
		return address.Address
	}
	if needsEncoding(address.Name) {
		return encodeWord(address.Name) + " <" + address.Address + ">"
	}
	return address.String()
}

func formatAddressList(addresses []*mail.Address) string {
	formatted := make([]string, len(addresses))
	for i, address := range addresses {
		formatted[i] = formatAddress(address)
	}
	return strings.Join(formatted, ", ")
}

// fold wraps a header at spaces so that no line exceeds about 76 characters, unless a single word
// (an encoded word is never longer than 75) is longer than that. Encoded words from the mime package
// already come folded with CRLF + space between them, so existing breaks are kept.
func fold(name, value string) string {
	var out strings.Builder
	out.WriteString(name)
	out.WriteByte(':')
	line := len(name) + 1
	first := true
	for _, chunk := range strings.Split(value, "\r\n ") {
		forced := !first // a break the encoder already made is kept
		first = false
		for i, word := range strings.Split(chunk, " ") {
			switch {
			case forced && i == 0, line > 1 && line+1+len(word) > foldAt:
				// Folding also applies before the first word: an encoded word of 75 characters
				// after "Subject: " would otherwise make the first line longer than 78.
				out.WriteString("\r\n ")
				line = 1
			default:
				out.WriteByte(' ')
				line++
			}
			out.WriteString(word)
			line += len(word)
		}
	}
	return out.String()
}

// headerSegment is a run of spaces and the word after it, trailing spaces staying with the last word.
var headerSegment = regexp.MustCompile(` +[^ ]+(?: +$)?`)

// foldExtra folds a caller's header so that its value arrives byte for byte: a fold only puts a CRLF
// before spaces already there, and never leaves a line of spaces alone, which fold would for a run of
// them.
func foldExtra(name, value string) string {
	var out strings.Builder
	out.WriteString(name)
	out.WriteByte(':')
	line := out.Len()
	for _, segment := range headerSegment.FindAllString(" "+value, -1) {
		if line+len(segment) > foldAt {
			out.WriteString("\r\n")
			line = 0
		}
		out.WriteString(segment)
		line += len(segment)
	}
	return out.String()
}

// newMessageID builds a unique Message-ID in the domain of the From address.
func newMessageID(from string) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	domain := "localhost"
	if address, err := mail.ParseAddress(from); err == nil {
		if at := strings.LastIndexByte(address.Address, '@'); at >= 0 && utf8.ValidString(address.Address[at+1:]) {
			domain = address.Address[at+1:]
		}
	}
	return "<" + hex.EncodeToString(random) + "@" + domain + ">", nil
}
