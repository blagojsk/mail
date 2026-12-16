package mail

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

const maxFilenameLength = 255

// Attachment is one file travelling with a [Mail]: a name the recipient sees, a media type, and
// the bytes.
//
// Bytes, deliberately: not a file name to open, not a reader. A path would make this library read
// a filesystem it knows nothing about, at a moment it does not choose, and a reader would make an
// Attachment single-use and impossible to hand to two transports or to assert on twice in a test.
// The caller has already decided where the content came from; this value only carries it.
//
// The content is copied on the way in and on the way out, so a slice a caller keeps a reference to
// cannot change what a transport sends. Attachment is immutable and compared with
// [Attachment.Equal] (the bytes are part of the value, so == is not available).
//
// There is no size limit here. Every provider has one and they differ; the consumer knows which
// provider it configured and what its own users may upload, so refusing at a number this library
// invented would be a guess enforced in the wrong place. A provider that says no says so as a
// [TransportError].
type Attachment struct {
	filename    string
	contentType string
	content     []byte
}

// NewAttachment builds an attachment.
//
// filename is what the recipient's client shows, at most 255 characters, with no CR or LF (they
// would end the MIME header carrying it) and no / or \ (a path is not a filename, and a
// recipient's client may treat one as one). contentType is the media type, application/pdf and the
// like, with no CR or LF for the same reason. content is never empty: an attachment nobody can
// open is a bug, not a file.
func NewAttachment(filename, contentType string, content []byte) (Attachment, error) {
	if len(content) == 0 {
		return Attachment{}, check.Invalid("content", "content must not be empty")
	}
	name, err := filenameOf(filename)
	if err != nil {
		return Attachment{}, err
	}
	media, err := headerValue(contentType, "contentType")
	if err != nil {
		return Attachment{}, err
	}
	return Attachment{filename: name, contentType: media, content: bytes.Clone(content)}, nil
}

// Filename is the name the recipient's client shows.
func (a Attachment) Filename() string { return a.filename }

// ContentType is the media type. Only SMTP writes it; the HTTP providers derive the type from the
// filename's extension.
func (a Attachment) ContentType() string { return a.contentType }

// Content returns a copy of the bytes: the slice this value holds is never handed out.
func (a Attachment) Content() []byte { return bytes.Clone(a.content) }

// Size is the size in bytes, which is what a caller checking a provider's limit actually wants.
func (a Attachment) Size() int { return len(a.content) }

// Equal is value equality, including the bytes.
func (a Attachment) Equal(other Attachment) bool {
	return a.filename == other.filename &&
		a.contentType == other.contentType &&
		bytes.Equal(a.content, other.content)
}

// String gives the size, never the bytes. An attachment is often a document about a person, and a
// default formatting of the struct would put whatever it holds into any log line that prints it.
func (a Attachment) String() string {
	return "Attachment[filename=" + a.filename +
		", contentType=" + a.contentType +
		", size=" + strconv.Itoa(len(a.content)) + " bytes]"
}

// GoString keeps %#v from printing the bytes either.
func (a Attachment) GoString() string { return a.String() }

func filenameOf(filename string) (string, error) {
	value, err := headerValue(filename, "filename")
	if err != nil {
		return "", err
	}
	if n := utf8.RuneCountInString(value); n > maxFilenameLength {
		return "", check.Invalid("filename", "filename must be at most %d characters, was: %d", maxFilenameLength, n)
	}
	if strings.ContainsAny(value, `/\`) {
		return "", check.Invalid("filename", "filename must not contain a path separator, was: %s", value)
	}
	return value, nil
}

func headerValue(value, field string) (string, error) {
	if check.IsBlank(value) {
		return "", check.Invalid(field, "%s must not be blank", field)
	}
	if strings.ContainsAny(value, "\r\n") {
		return "", check.Invalid(field, "%s must not contain a line break: it would inject a MIME header", field)
	}
	return value, nil
}
