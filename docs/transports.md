# Transports

## Purpose

Transports covers every `Mailer` implementation's wire facts: SMTP, the Brevo and Resend API mailers, and the two
implementations that touch no network at all.

## Requirements

### Requirement: SmtpMailer builds one jakarta.mail Session per mailer from SmtpConfig
A `jakarta.mail` `Session` SHALL be built once per mailer from `SmtpConfig`, holding `mail.smtp.host`, `.port`,
`.auth` (only with credentials), `.starttls.enable`, `.starttls.required`, `.connectiontimeout`, `.timeout`,
`.writetimeout` and `.from`.

#### Scenario: Session properties are set from SmtpConfig
- **WHEN** a `SmtpMailer` is constructed from a `SmtpConfig`
- **THEN** the `Session` holds `mail.smtp.host`, `.port`, `.starttls.enable`, `.starttls.required`,
  `.connectiontimeout`, `.timeout`, `.writetimeout` and `.from` from that config

#### Scenario: .auth is set only when credentials are present
- **WHEN** `SmtpConfig` carries no credentials
- **THEN** `mail.smtp.auth` is not set on the `Session`

### Requirement: starttls.required without starttls.enable is refused by SmtpConfig
`SmtpConfig` SHALL refuse `starttls.required` without `starttls.enable`, because jakarta.mail reads the first only
when the second is set.

#### Scenario: starttls.required set without starttls.enable
- **WHEN** `SmtpConfig` is built with `starttls.required` but without `starttls.enable`
- **THEN** it is refused

### Requirement: Per-message SMTP headers
Per message: `From` SHALL be the mail's `Sender` when it has one and `config.from()` otherwise, while the envelope
sender SHALL stay `config.from()` so bounces return to the relay's own address; `To`, `Subject` and every text part
SHALL be UTF-8; `Reply-To` SHALL come from the mail, else from the config; a sent date SHALL be set. A non-ASCII
display name SHALL travel as an RFC 2047 encoded word.

#### Scenario: From uses the mail's own Sender when present
- **WHEN** a `Mail` carries a `Sender`
- **THEN** the SMTP `From` header is that `Sender`'s address and display name

#### Scenario: From falls back to config.from() without a Sender
- **WHEN** a `Mail` carries no `Sender`
- **THEN** the SMTP `From` header is `config.from()`

#### Scenario: The envelope sender always stays config.from()
- **WHEN** any message is sent, with or without a `Sender`
- **THEN** the envelope sender stays `config.from()`, so bounces return to the relay's own address

#### Scenario: Reply-To comes from the mail, else the config
- **WHEN** a `Mail` carries its own reply-to
- **THEN** that value is used for `Reply-To`
- **AND** otherwise the config's reply-to is used

#### Scenario: A non-ASCII display name is RFC 2047 encoded
- **WHEN** a `From` or `Sender` display name contains non-ASCII characters
- **THEN** it travels as an RFC 2047 encoded word

### Requirement: SMTP writes extra headers byte for byte
`SmtpMailer` SHALL write a mail's extra headers, in their order, after `MIME-Version` and before the body's
`Content-*` headers. A value SHALL be written as given, with no encoding. A line longer than 76 characters is folded
by putting a `CRLF` before spaces the value already has (or before the value, after the colon), never inside a word
and never leaving a line of spaces only, so unfolding gives back the value byte for byte. A word longer than 76
stands on a line of its own, which the construction rule keeps within 998.

#### Scenario: The unsubscribe headers
- **WHEN** a mail carries the two headers of RFC 8058 section 8.2
- **THEN** the message holds both, `List-Unsubscribe` folded at the space between its two URLs

#### Scenario: A long URL is not broken
- **WHEN** a header value is one URL longer than 76 characters
- **THEN** it follows `Name:` on a continuation line, whole

### Requirement: SMTP body shape follows message content
The MIME shape SHALL follow what the message has:

| The message has | MIME |
|---|---|
| text only | one `text/plain; charset=UTF-8` part |
| text and HTML | `multipart/alternative`, **text part first** (RFC 2046 orders least- to most-faithful and a client renders the last part it understands) |
| attachments | `multipart/mixed`: the body above as the first part, then one part each, `Content-Disposition: attachment`, `Content-Transfer-Encoding: base64`, with the given filename and media type |

#### Scenario: Text-only message is a single text/plain part
- **WHEN** a `Mail` has no HTML body and no attachments
- **THEN** the message is one `text/plain; charset=UTF-8` part

#### Scenario: Text and HTML message is multipart/alternative with text first
- **WHEN** a `Mail` has an HTML body
- **THEN** the message is `multipart/alternative` with the text part first

#### Scenario: Attachments wrap the body in multipart/mixed
- **WHEN** a `Mail` carries attachments
- **THEN** the message is `multipart/mixed`, with the body (itself `multipart/alternative` when there is an HTML
  version) as the first part, followed by one part per attachment, each `Content-Disposition: attachment`,
  `Content-Transfer-Encoding: base64`, with the given filename and media type

### Requirement: Brevo posts to {baseUri}/smtp/email with an ordered body
`BrevoApiMailer` SHALL `POST {baseUri}/smtp/email`, `baseUri` defaulting to `https://api.brevo.com/v3`, with headers
`api-key`, `content-type: application/json`, `accept: application/json`, and body keys in this order:

```json
{"sender":{"email":"…","name":"…"},"to":[{"email":"…"}],"replyTo":{"email":"…"},
 "subject":"…","textContent":"…","htmlContent":"…",
 "attachment":[{"name":"invoice.pdf","content":"<base64>"}],
 "headers":{"List-Unsubscribe":"<https://…>"}}
```

`name`, `replyTo`, `htmlContent`, `attachment` and `headers` SHALL be omitted entirely when absent — an empty
`htmlContent` is an HTML body that renders to nothing, which is a blank mail rather than a plain-text one.

`headers` is the object Brevo documents for custom headers, holding the mail's extra headers in order with their
names as given. Brevo documents that it converts a name to Title-Case (`X-ID` arrives as `X-Id`) and that standard
email headers are not supported there.

#### Scenario: Default base URI
- **WHEN** `BrevoConfig` sets no `base-url`
- **THEN** `BrevoApiMailer` posts to `https://api.brevo.com/v3/smtp/email`

#### Scenario: Body keys are written in order
- **WHEN** `BrevoApiMailer` writes the request body
- **THEN** the keys appear in this order: `sender`, `to`, `replyTo`, `subject`, `textContent`, `htmlContent`,
  `attachment`, `headers`

#### Scenario: htmlContent is omitted, not written empty, when absent
- **WHEN** a `Mail` has no HTML body
- **THEN** the `htmlContent` key is omitted entirely from the request body, not written as an empty string

### Requirement: Resend posts to {baseUri}/emails with an ordered body
`ResendApiMailer` SHALL `POST {baseUri}/emails`, `baseUri` defaulting to `https://api.resend.com`, with headers
`authorization: Bearer …`, `content-type: application/json`, `accept: application/json`, and body keys in this
order:

```json
{"from":"Org d.o.o. <billing@org.example>","to":["…"],"reply_to":"…",
 "subject":"…","text":"…","html":"…",
 "attachments":[{"filename":"invoice.pdf","content":"<base64>"}],
 "headers":{"List-Unsubscribe":"<https://…>"}}
```

`from` SHALL be the bare address without a display name, and an RFC 5322 `name-addr` with one — the name quoted
when it contains a special character. `reply_to`, `html`, `attachments` and `headers` SHALL be omitted when absent.
`headers` is the object Resend documents for custom headers, holding the mail's extra headers in order.

#### Scenario: Default base URI
- **WHEN** `ResendConfig` sets no `base-url`
- **THEN** `ResendApiMailer` posts to `https://api.resend.com/emails`

#### Scenario: from is a bare address without a display name
- **WHEN** no sender display name is set
- **THEN** `from` is written as the bare address

#### Scenario: from is a quoted RFC 5322 name-addr with a display name containing a special character
- **WHEN** a sender display name is set and contains a special character
- **THEN** `from` is written as an RFC 5322 `name-addr` with the name quoted

#### Scenario: reply_to, html and attachments are omitted when absent
- **WHEN** a `Mail` carries no reply-to, no HTML body, no attachments, or no extra headers
- **THEN** the corresponding key (`reply_to`, `html`, `attachments`, `headers`) is omitted from the request body

### Requirement: Both API mailers share JSON writing, error mapping, and attachment media-type derivation
The request body SHALL be written with `internal.Json`, so neither artifact carries a JSON dependency. Anything
outside 2xx SHALL become a `MailTransportException` carrying the status and up to 500 characters of the provider's
body; an `IOException` SHALL become one carrying the cause; an interrupt SHALL restore the thread's flag before
throwing. Both providers SHALL derive an attachment's media type from the filename's extension, so
`Attachment.contentType()` is a fact only SMTP reads.

#### Scenario: A non-2xx response becomes a MailTransportException with a truncated body
- **WHEN** the provider responds outside the 2xx range
- **THEN** a `MailTransportException` is thrown carrying the status code and up to 500 characters of the response
  body

#### Scenario: An IOException becomes a MailTransportException carrying the cause
- **WHEN** the HTTP call raises an `IOException`
- **THEN** a `MailTransportException` is thrown carrying that exception as its cause

#### Scenario: An interrupt restores the thread's interrupted flag before throwing
- **WHEN** the sending thread is interrupted during the HTTP call
- **THEN** the thread's interrupted flag is restored before the exception is thrown

#### Scenario: Attachment media type is derived from the filename extension
- **WHEN** either API mailer sends an attachment
- **THEN** its media type is derived from the filename's extension, not from `Attachment.contentType()`

### Requirement: LoggingMailer renders and logs at WARNING, sending nothing
`LoggingMailer` SHALL render the mail and log the text body at `WARNING` through `System.Logger`, sending nothing.
It is what an application with no mail configuration gets, so it still boots. It logs no attachment, sender or extra
header.

#### Scenario: LoggingMailer sends nothing and logs the rendered text body
- **WHEN** `LoggingMailer.send` is called
- **THEN** it renders the mail, logs the text body at `WARNING`, and sends nothing over any network

### Requirement: RecordingMailer renders and keeps every message in memory
`RecordingMailer` SHALL render and keep every message in memory — subject, both bodies, attachments, sender and
extra headers — so a consumer's suite asserts on the text a recipient would read. `failWith` SHALL make subsequent
sends throw.

#### Scenario: RecordingMailer captures the rendered fields
- **WHEN** `RecordingMailer.send` is called
- **THEN** the subject, both bodies, attachments, sender and headers it rendered are kept in memory and retrievable

#### Scenario: failWith makes subsequent sends throw
- **WHEN** `failWith` has been called on a `RecordingMailer`
- **THEN** subsequent calls to `send` throw the given exception
