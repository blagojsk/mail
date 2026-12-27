# Contract

## Purpose

Contract covers the domain-free vocabulary every transport shares — the types, what each one is, and what is
refused eagerly at construction rather than allowed to reach a transport.

## Requirements

### Requirement: No domain type appears in any contract signature
The contract SHALL carry no domain type in any signature — not `Mail`, not `Mailer`, not a helper, not "just for
convenience". A recipient SHALL be an address, a message SHALL be a template id and a `Map<String, String>`, and
that SHALL be the whole vocabulary.

A mail service taking domain entities cannot be shared between two products, cannot be tested without constructing
whatever object graph the template happens to walk, and grows one method per message until the interface is a
catalogue.

#### Scenario: Mail carries only an address, a template id and variables
- **WHEN** a `Mail` is constructed
- **THEN** its recipient is an address, its message is a `templateId` and a `Map<String, String>`
- **AND** no domain type (a `User`, an `Order`, a `Subscription`) appears anywhere in the signature

### Requirement: No product wording lives in the library
Not a subject, not a greeting, not a signature, not a fallback sentence, not a default `From` address, not a
language name SHALL live in this library. Every character a recipient reads SHALL come from the consumer's own
`TemplateCatalog`. A test fixture may invent text, but it never ships.

#### Scenario: A consumer's TemplateCatalog is the sole source of wording
- **WHEN** a mail is rendered
- **THEN** every character a recipient reads comes from the consumer's own `TemplateCatalog` implementation
- **AND** no subject, greeting, signature, default From address, or language name is defined in `src/main`

### Requirement: The contract types
The contract SHALL consist of these types:

| Type | Is |
|---|---|
| `Mailer` | one method, `send(Mail)`. Every implementation is thread-safe, renders before it touches a network, and throws rather than swallowing |
| `Mail` | recipient, locale, templateId, variables, optional replyTo, attachments (empty by default), optional sender, extra headers (empty by default) |
| `Sender` | an address and an optional display name — the identity ONE message is sent as |
| `Attachment` | filename, contentType, bytes. Value equality includes the bytes; the content is copied in and out; `toString` gives the size and never the content |
| `MailTemplate` | subject, body, optional htmlBody, held by the consumer's catalogue |
| `TemplateCatalog` | `resolve(templateId, locale)` to an `Optional<MailTemplate>`; the one interface a consumer implements |
| `RenderedMail` | what a transport writes: recipient, subject, body, htmlBody, replyTo, sender, attachments, headers |
| `RecordedMail` | one `RecordingMailer` capture: the `Mail` and the `RenderedMail` it became |
| `MailException` | unchecked, with `TemplateNotFoundException`, `TemplateRenderingException` and `MailTransportException` (carrying an HTTP `statusCode()` when there was one) |

#### Scenario: Every Mailer implementation is thread-safe, renders before touching a network, and throws
- **WHEN** any `Mailer` implementation's `send` is called
- **THEN** it is thread-safe, renders the mail before it touches a network, and throws rather than swallowing a
  failure

#### Scenario: Attachment equality includes the bytes and toString never reveals content
- **WHEN** two `Attachment` instances are compared, or one is converted with `toString`
- **THEN** equality includes the bytes
- **AND** `toString` reports only the size, never the content

### Requirement: Construction refuses invalid input eagerly, not as a MailException
Construction SHALL refuse, as `IllegalArgumentException` or `NullPointerException` rather than `MailException`: an
address that is not `local@domain`, a control character in any address or display name, an ill-formed language tag,
a blank required field, an attachment filename over 255 characters or containing `CR`, `LF`, `/` or `\`, an empty
attachment, and a subject with a line break.

#### Scenario: An address that is not local@domain is refused
- **WHEN** a `Mail` or `Sender` is constructed with an address that is not `local@domain`
- **THEN** construction is refused with `IllegalArgumentException`

#### Scenario: A control character in an address or display name is refused
- **WHEN** an address or a display name carries a control character
- **THEN** construction is refused

#### Scenario: An ill-formed language tag is refused
- **WHEN** `Mail` is constructed with an ill-formed IETF language tag
- **THEN** construction is refused

#### Scenario: A blank required field is refused
- **WHEN** a required field is blank
- **THEN** construction is refused

#### Scenario: An attachment filename over 255 characters, or containing CR, LF, / or \, is refused
- **WHEN** an `Attachment` is constructed with a filename over 255 characters, or containing `CR`, `LF`, `/` or `\`
- **THEN** construction is refused

#### Scenario: An empty attachment is refused
- **WHEN** an `Attachment` is constructed with no bytes
- **THEN** construction is refused

#### Scenario: A subject with a line break is refused
- **WHEN** a `MailTemplate`'s subject carries a line break
- **THEN** construction is refused

### Requirement: Mail refuses a recipient containing CR or LF
`Mail` SHALL refuse a recipient containing `CR` or `LF`, checked at construction so every transport inherits it.
Those characters end a header over SMTP, so an address carrying one injects arbitrary headers.

#### Scenario: A recipient containing CR or LF is refused at construction
- **WHEN** `Mail` is constructed with a recipient address containing `CR` or `LF`
- **THEN** construction is refused
- **AND** every transport inherits the refusal, since the check runs once at construction

### Requirement: A Mail may carry extra headers, in the caller's order
`Mail` SHALL carry an ordered map of extra header fields, empty by default, such as `List-Unsubscribe` (RFC 2369) and
`List-Unsubscribe-Post` (RFC 8058). The library SHALL pass them through without reading them: it keeps no list and
handles no unsubscribe request. In Java it is a `Map<String, String>` iterated in the given map's order; in Go it is a
slice of `Header`, built by `NewHeader`.

#### Scenario: Headers keep their order and are copied
- **WHEN** a `Mail` is given headers and the caller then changes its own map or slice
- **THEN** the `Mail` holds what it was given, in that order

#### Scenario: A mail without headers is unchanged
- **WHEN** a `Mail` carries no headers
- **THEN** every transport writes exactly what it wrote before headers existed

### Requirement: A header that may not be set is refused at construction
Construction SHALL refuse, as `IllegalArgumentException` in Java and `ErrInvalid` in Go: a name that is not an
RFC 5322 field name (printable US-ASCII, no colon, no space); a name repeated ignoring case; `From`, `To`, `Cc`,
`Bcc`, `Sender`, `Reply-To`, `Subject`, `Date`, `Message-ID`, `MIME-Version` or any `Content-*`, ignoring case; a
value that is blank or holds anything but printable US-ASCII, so no `CR`, `LF`, tab or other control character; and
a header that cannot be folded at its own spaces into lines of at most 998 characters (RFC 5322 section 2.1.1): a
name of 998 characters or more, or a run of spaces and the word after it longer than 998, the space after the colon
counted and trailing spaces belonging to the last word. The refusal SHALL NOT quote a value. The rule is the same
for every transport, whether or not it folds.

#### Scenario: A value carrying CR or LF is refused
- **WHEN** a header value holds `CR` or `LF`
- **THEN** construction is refused, so nothing can inject a header or a body

#### Scenario: A header the library writes is refused
- **WHEN** a header is named `Subject`, `bcc` or `Content-Type`
- **THEN** construction is refused

#### Scenario: A word too long for a line is refused rather than broken
- **WHEN** a value holds a word of 998 characters
- **THEN** construction is refused
