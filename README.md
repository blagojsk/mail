# mail

A small transactional-mail library for Go and Java, built to be shared between products that have nothing
else in common.

Its whole idea is a contract that knows nothing about your domain: a message is an **address**, a
**language tag**, a **template id** and a **`map[string]string`**. No `User`, no `Order`, no
`Subscription` appears in any signature here, and none ever will — that is the mistake this library
exists to undo. Your wording stays yours; you implement one interface that hands back the text for a
given template and language, and the library substitutes, sends, and refuses loudly when something
does not line up.

**Requires Go 1.27 or newer.** Apache-2.0. Not affiliated with Brevo (Sendinblue) or Resend — both mailers are
independent clients written against those providers' public APIs.

Both languages are maintained at behavioural parity and versioned on their own: the Go module is released by a
`golang/vX.Y.Z` tag, the Java artifacts by a `vX.Y.Z` tag. The rest of this file is written in Go terms, with the
exact differences in the "Java" section below; the vectors in `testdata/conformance.json` are answered identically by
both, down to the SMTP DATA bytes.

## What you get

- **`mail.Mailer`** — one method, `Send(ctx, Mail) error`, with five implementations:
  - **`smtp.Mailer`** — `net/smtp`, with STARTTLS opportunistic or required, and LOGIN or PLAIN.
  - **`brevo.Mailer`** — Brevo's v3 `POST /smtp/email`, over `net/http`.
  - **`resend.Mailer`** — Resend's `POST /emails`, the same way.
  - **`mail.LoggingMailer`** — sends nothing and logs at `WARN`. What an unconfigured application
    gets, so it still boots.
  - **`mail.RecordingMailer`** — an in-memory, concurrency-safe test double that **renders**, so your
    suite asserts on the text a recipient would actually read.
- **`mail.TemplateCatalog`** — the one interface you implement. Your text, your languages, your fallback.
- **`mail.TemplateRenderer`** — `{{name}}` substitution, strict: a placeholder with no variable is an error.
- **A plain-text body, and an optional HTML alternative.** Text is mandatory; the HTML version is a
  second template body, substituted from the same variables, with **every substituted value
  HTML-escaped**.
- **`mail.Attachment`** — a filename, a media type and bytes. `multipart/mixed` over SMTP, a base64 array
  to either API.
- **`mail.Sender`** — an optional per-message From, for one process sending on behalf of many
  organisations. Without one, the transport's configured From applies.
- **`config`** — reads the `MAIL_*` environment and picks one mailer from it, falling back to the
  logging one so an application with no mail configuration still starts.

**No third-party runtime dependency.** The standard library is all the library's packages import; SMTP is its own
package, so a consumer of an HTTP provider links no SMTP client. `go.mod` does require two MIT-licensed modules,
`github.com/emersion/go-smtp` and `github.com/emersion/go-sasl`, which only the tests import (the in-process SMTP
server): they appear in your module graph and `go.sum`, but never in your binary.

## Install

```
go get github.com/blagojsk/mail/golang@latest
```

The module lives in the `golang/` directory of the repository, so its import path ends in `/golang` and its tags are
`golang/vX.Y.Z`.

```go
import (
    "github.com/blagojsk/mail/golang/mail"
    "github.com/blagojsk/mail/golang/mail/brevo"
    "github.com/blagojsk/mail/golang/mail/config"
    "github.com/blagojsk/mail/golang/mail/resend"
    "github.com/blagojsk/mail/golang/mail/smtp"
)
```

## Quickstart

**1. Hold your own text.** A `TemplateCatalog` is a function: template id and language tag in, text
out. Anything can back it — a map, embedded files, a database. Nothing about it is prescribed except
that an unknown combination returns `false`.

```go
mk, _ := mail.NewMailTemplate("Вашата претплата е активна",
    "Здраво {{name}},\n\nПретплатата {{plan}} важи до {{endDate}}.")
en, _ := mail.NewMailTemplate("Your subscription is active",
    "Hi {{name}},\n\nYour {{plan}} subscription runs until {{endDate}}.")
en, _ = en.WithHTMLBody("<p>Hi {{name}},</p><p>Your {{plan}} subscription runs until {{endDate}}.</p>")

templates := map[string]mail.MailTemplate{
    "subscription-activated/mk": mk,
    "subscription-activated/en": en,
}
catalog := mail.CatalogFunc(func(templateID, locale string) (mail.MailTemplate, bool) {
    t, ok := templates[templateID+"/"+locale]
    return t, ok
})
```

**2. Build a mailer.**

```go
renderer, _ := mail.NewTemplateRenderer(catalog)

cfg, _ := brevo.NewConfig(os.Getenv("BREVO_API_KEY"), "noreply@example.com",
    brevo.WithSenderName("Example"),
    brevo.WithReplyTo("support@example.com"))
var mailer mail.Mailer
mailer, _ = brevo.NewMailer(cfg, renderer)
```

**3. Send.** Variables are strings you have already formatted — dates, prices and quantities are
your locale conventions, not a mail library's.

```go
msg, err := mail.NewMail("customer@example.com", "mk", "subscription-activated", map[string]string{
    "name":    user.DisplayName,
    "plan":    "BUSINESS",
    "endDate": subscription.EndDate.Format("02.01.2006"),
})
if err != nil {
    return err // a bug in the caller: the address or the tag is malformed
}
err = mailer.Send(ctx, msg)
```

The call site above never changes. Only the mailer does — over SMTP:

```go
cfg, _ := smtp.NewConfig("smtp.example.com", 587, "noreply@example.com",
    smtp.WithCredentials("apikey", os.Getenv("SMTP_PASSWORD")),
    smtp.WithReplyTo("support@example.com"),
    smtp.WithStartTLSRequired(true))
mailer, _ := smtp.NewMailer(cfg, renderer)
```

or through Resend, whose config is the Brevo one with a different key:

```go
cfg, _ := resend.NewConfig(os.Getenv("RESEND_API_KEY"), "noreply@example.com",
    resend.WithSenderName("Example"))
mailer, _ := resend.NewMailer(cfg, renderer)
```

## Choosing a transport from the environment

`config.NewMailer` builds exactly one mailer from the `MAIL_*` variables, so a deployment picks its provider without a
code change. Pass `smtp.FromProperties` to make SMTP selectable (a consumer of an HTTP provider never imports it):

```go
props, err := config.FromEnvironment()
if err != nil {
    return err
}
mailer, err := config.NewMailer(props, renderer, config.WithSMTP(smtp.FromProperties))
```

Which `Mailer` you get, highest precedence first:

| Condition | Mailer |
|---|---|
| `MAIL_HOST` **and** `MAIL_FROM` set, and `config.WithSMTP` given | `smtp.Mailer` |
| `MAIL_BREVO_API_KEY` and `MAIL_RESEND_API_KEY` both set | **an error**, `config.ErrBothProviders` |
| `MAIL_BREVO_API_KEY` **and** `MAIL_FROM` set | `brevo.Mailer` |
| `MAIL_RESEND_API_KEY` **and** `MAIL_FROM` set | `resend.Mailer` |
| none of the above | `mail.LoggingMailer`, with a `WARN` saying which piece is missing |

**Two API keys is a refusal, not a precedence.** SMTP outranks both, but Brevo and Resend are the same kind of thing
with no rule between them, and picking one would send every message through a provider nobody chose. A deployment that
also set `MAIL_HOST` never reaches the check, because SMTP has already answered the question.

A variable that is set but empty counts as unset: `MAIL_HOST=${MAIL_HOST:-}` is what a deployment writes, and "present
and empty" must not mean "configured".

| Environment variable | Default | |
|---|---|---|
| `MAIL_FROM` | — | The From address. **Required** for any real transport. |
| `MAIL_REPLY_TO` | none | Added to every message; a `Mail`'s own reply-to wins. |
| `MAIL_HOST` | none | Selects SMTP. |
| `MAIL_PORT` | `587` | |
| `MAIL_USERNAME` | none | Blank means no SMTP AUTH. |
| `MAIL_PASSWORD` | none | |
| `MAIL_START_TLS` | `true` | Attempt a STARTTLS upgrade. Opportunistic on its own. |
| `MAIL_START_TLS_REQUIRED` | `false` | Refuse a server that does not offer STARTTLS. Recommended on port 587 — see below. |
| `MAIL_TIMEOUT` | `10s` | Connect and read. A Go duration, or a bare number of milliseconds. |
| `MAIL_BREVO_API_KEY` | none | Selects Brevo. |
| `MAIL_BREVO_SENDER_NAME` | none | Display name beside the From address. |
| `MAIL_BREVO_BASE_URL` | `https://api.brevo.com/v3` | For a test server or a proxy. |
| `MAIL_RESEND_API_KEY` | none | Selects Resend. |
| `MAIL_RESEND_SENDER_NAME` | none | Display name beside the From address. |
| `MAIL_RESEND_BASE_URL` | `https://api.resend.com` | For a test server or a proxy. |

Setting `MAIL_HOST` (or either API key) **without** `MAIL_FROM` is a half-configuration: you get the logging mailer
and a `WARN` saying exactly that, rather than a mailer that fails on its first real message.

## Attachments

A file is a filename, a media type and bytes — never a path or a reader. A path would make this library read a
filesystem it knows nothing about; a reader would make an attachment single-use and impossible to hand to two
transports or to assert on twice.

```go
pdf := invoicePDFBytes() // yours: rendered, downloaded, read from disk
attachment, err := mail.NewAttachment("invoice.pdf", "application/pdf", pdf)
if err != nil {
    return err
}
msg = msg.WithAttachments([]mail.Attachment{attachment})
```

The bytes are copied in and copied out, so nothing a caller keeps a reference to can change what a transport sends. A
filename may not contain `CR`, `LF`, `/` or `\` and may not exceed 255 characters; the first two would end the MIME
header carrying it and the second two are a path, not a name. An empty attachment is refused.

On the wire:

| Transport | Shape |
|---|---|
| SMTP | `multipart/mixed`: the body first (itself the `multipart/alternative` when there is an HTML version), then one `Content-Disposition: attachment` part per file, base64, with the given filename and media type |
| Brevo | `"attachment": [{"name": "invoice.pdf", "content": "<base64>"}]` — their API takes the media type from the filename's extension, so `ContentType` reaches SMTP and not them |
| Resend | `"attachments": [{"filename": "invoice.pdf", "content": "<base64>"}]` — same story, same reason |

**There is no size limit in this library, and that is deliberate.** Every provider caps the total size of a message's
attachments and the caps differ. You know which provider you configured and what your own users may upload; a limit
invented here would be a guess enforced in the wrong place. A provider that says no says so as a `*mail.TransportError`.

## Sending as somebody else

One process often sends for many organisations, and "who this mail is from" is then a row in your database rather than a
line in a deployment's configuration. A `Mail` may carry its own `Sender`: an address, and optionally the name a
recipient's client shows instead of it.

```go
sender, err := mail.NewSender(organisation.MailFrom, organisation.DisplayName)
if err != nil {
    return err
}
msg = msg.WithSender(sender)
```

**A mail without one is sent exactly as the transport's configured From** — which is what most consumers want. **This is
not a default From arriving in the library**: there is no address here and no fallback to one, and a `Sender` is your own
data for one message, the same relationship this library has with a subject or a recipient.

| Transport | Shape |
|---|---|
| SMTP | the `From` header, name and address; the envelope sender stays the relay's configured one, so a bounce still comes back where it can be read |
| Brevo | replaces the whole `sender` object, display name included |
| Resend | `"from": "Org d.o.o. <billing@org.example>"` |

An address with a `CR` or `LF` is refused at construction, exactly as a recipient's is, and so is a display name carrying
one — a `From` header is a header too. Reply-To is left alone: who a message is from and where a reply should go are
separate decisions.

Whether a relay will accept a given From is the relay's decision, and SPF, DKIM and DMARC for the domains you send as are
yours to arrange. This library writes what it was given.

## Extra headers

A `Mail` may carry header fields of your own, in order, such as the pair a newsletter needs for one-click
unsubscribe (RFC 2369, RFC 8058):

```go
unsubscribe, err := mail.NewHeader("List-Unsubscribe", "<"+url+">")
if err != nil {
    return err
}
oneClick, _ := mail.NewHeader("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
msg, err = msg.WithHeaders([]mail.Header{unsubscribe, oneClick})
```

In Java it is `mail.withHeaders(map)`; pass a `LinkedHashMap` to fix the order. The library only passes them
through: the list, the unsubscribe endpoint and the DKIM signature covering these headers are yours and your
relay's. A name the library writes itself, anything but printable US-ASCII, and a value that cannot be folded into
998-character lines are refused; [`docs/contract.md`](docs/contract.md) has the rule.

| Transport | Shape |
|---|---|
| SMTP | header lines, folded only at spaces the value already has, so a URL arrives whole |
| Brevo | the `headers` object; Brevo converts names to Title-Case and may add unsubscribe headers of its own |
| Resend | the `headers` object |

## Rendering, and why it is strict

Placeholders are `{{name}}` — exactly that, no spaces inside the braces. Substitution is single-pass, so a variable whose
*value* contains `{{other}}` is inserted literally and never re-scanned.

**A placeholder with no matching variable is a `*mail.TemplateRenderingError`.** The alternative, substituting an empty
string, produces a mail that is delivered, permanent, and wrong in a way nobody sees: "Total: " passes every automated
check and is noticed only by the customer. Variables you supply and no template uses are fine, silently — one map often
serves several templates.

To pin the agreement in a test, ask what a template needs:

```go
got := mail.RequiredVariables(template) // ["name", "plan", "endDate"], in order of first appearance
```

That turns "somebody will notice in production" into a failing build the moment a template starts referencing a variable
its call site does not supply.

### The HTML body, and what it escapes

A template's HTML body is an alternative. Both bodies are substituted from the same variables, so they cannot drift into
saying different things — but **every value substituted into the HTML body is HTML-escaped** (`&`, `<`, `>`, `"`, `'`), and
the text body's are not.

A `name` of `<b>Jane</b>` reaches the text body verbatim and the HTML body as `&lt;b&gt;Jane&lt;/b&gt;`. **The template
author writes the markup; a variable is data.** Anything else means whoever typed a value decides what the mail looks
like — and a value that closes a quoted attribute decides more than that.

Text stays mandatory: a message with no text part reads worse in a plain-text client, in a screen reader and in a spam
filter, and the text version is what your own suite asserts on. A template without an HTML body is a single `text/plain`
part over SMTP, and no `htmlContent` (Brevo) or `html` (Resend) key at all, rather than an empty one, which both
providers would read as an HTML body that renders to nothing.

On the wire, an HTML alternative is `multipart/alternative` with the **text part first** (RFC 2046 orders parts least- to
most-faithful, and a client renders the last one it understands).

### Language, and the fallback this library does not do

A mail's locale is an IETF language tag — `"mk"`, `"en"`, `"en-US"` — normalised to BCP 47 case, so `"MK"` and `"mk"` reach
your catalogue as the same string. An ill-formed tag (`"mk_MK"`, `"macedonian"`) is refused at construction.

**Your `Resolve` is the only place a fallback chain exists.** One product falls back from a regional tag to its base
language, another from every language to a single authoritative one, a third not at all because a missing translation must
fail before release. This library cannot pick for you and does not try: `false` becomes a `*mail.TemplateNotFoundError`,
never a guess and never a substitute language. No language is named anywhere in the library.

## Failure: it returns, and you decide

`Send` returns an error for everything — an unknown template, a missing variable, an SMTP refusal, a 401 from the API.
Nothing is swallowed here.

Most callers will log it and carry on, and they should: a transactional mail usually follows a database write that
already succeeded, and failing the request because a mail server hiccuped would undo real work for a notice.

```go
if err := mailer.Send(ctx, msg); err != nil {
    slog.Error("could not send", "template", msg.TemplateID(), "to", msg.Recipient(), "error", err)
}
```

But a library that swallowed on your behalf would take the choice away from the case that matters. A mail that *is* the
mechanism — an email-change confirmation link, a password reset — has nothing left to do if it was not sent, and a caller
that cannot tell will report success to a user who will never receive it. The decision belongs at the call site, which is
the only place that knows which kind of mail this is.

| Error | Means |
|---|---|
| `*mail.TemplateNotFoundError` (`mail.ErrTemplateNotFound`) | the catalogue had nothing for this id and locale |
| `*mail.TemplateRenderingError` (`mail.ErrTemplateRendering`) | a placeholder had no variable, or a value put a line break in the subject |
| `*mail.TransportError` (`mail.ErrTransport`) | the transport refused or was unreachable, or the context ended; `StatusCode()` for HTTP |

All three match `mail.ErrMail` with `errors.Is`. A **construction** refusal (`NewMail`, `NewAttachment`, `NewSender`, the
configs) matches `mail.ErrInvalid` instead and is not an `ErrMail`: it is a bug in the calling code, found before anything
was attempted.

## Testing your own mail

`RecordingMailer` is the double, and it **renders** — everything it captures went through the same renderer a real
transport uses.

```go
mailer, _ := mail.NewRecordingMailer(renderer)

subscriptionService.RecordPayment(ctx, paymentRequest)

sent, ok := mailer.LastTo("customer@example.com")
// ok; sent.TemplateID() == "subscription-activated", sent.Locale() == "mk"
// sent.Subject() == "Вашата претплата е активна"; strings.Contains(sent.Body(), "важи до 15.09.2026")
// html, hasHTML := sent.HTMLBody()
// sent.Attachments(); sent.Sender(); sent.Headers()
```

Everything a transport would have written is there: both bodies, the files, the extra headers, and the identity the
message would have gone out under — `Sender()` reports `false` when the transport's own From would have applied.

Asserting on the post-substitution text is the point: a double that kept only template ids passes happily while the
wording drifts and a required sentence quietly disappears from a template nobody re-read.

To test your own error handling, make it fail:

```go
mailer.FailWith(mail.NewTransportError("smtp down", errors.New("connection refused")))
// ... assert your code survives it ...
mailer.StopFailing()
```

## Non-goals

Deliberately absent. Each is a decision, not an oversight; [`docs/non-goals.md`](docs/non-goals.md) records which are
closed and which are only waiting, and on what.

- **No marketing mail, no lists, no unsubscribe handling.** This is transactional mail: a message a user's own action
  caused. Marketing mail is a different product with different law attached.
- **No webhooks, bounce handling or delivery reporting.** An API mailer reports what the provider answered synchronously
  and nothing more.
- **No provider-side templates.** Both APIs can hold your wording; using that would split templates across two systems and
  make a message untestable in the suite of the product that sends it.
- **No retries or queueing.** A transport failure is returned, once. Retrying is a decision about duplicate delivery that
  belongs where the send is scheduled.
- **No formatting helpers.** Dates, money and numbers are substituted as strings you formatted, in your own locale
  conventions.

## STARTTLS: opportunistic by default, required when you say so

Two flags, and only the second one is a promise.

- `smtp.WithStartTLS` (default `true`) upgrades the conversation to TLS **when the server advertises STARTTLS**, and falls
  back to plaintext, silently, when it does not.
- `smtp.WithStartTLSRequired` (default `false`) refuses a server that does not offer the extension: the send returns a
  `*mail.TransportError` instead of putting your message and your SMTP password on the wire in the clear.

**Turn it on for any relay on port 587.** That port exists for submission-with-STARTTLS; a relay there that suddenly stops
offering it is either misconfigured or not the relay you think you are talking to, and both are cases where failing is
the right answer.

```go
cfg, err := smtp.NewConfig("smtp.example.com", 587, "noreply@example.com",
    smtp.WithCredentials("apikey", os.Getenv("SMTP_PASSWORD")),
    smtp.WithStartTLSRequired(true))
```

The default is `false` only so that adopting this library does not change what an existing deployment does. Requiring
STARTTLS while STARTTLS is off is refused at construction rather than ignored — that pair would otherwise look like
transport security and be nothing of the kind.

The server's certificate is verified against its host name. For a private certificate authority, pass
`smtp.WithTLSConfig(&tls.Config{RootCAs: pool})`.

## Java

The same contract on Java 25: `net.simonovski:mail-core` (the contract, the renderer, the Brevo, Resend, logging and
recording mailers, and an optional Spring Boot 4.1 autoconfiguration; no mandatory runtime dependency) and
`net.simonovski:mail-smtp` (the SMTP mailer over jakarta.mail, the only artifact that brings it). Both are released
together at one version, from a `vX.Y.Z` tag, to Maven Central. The parent pom is `net.simonovski:mail`.

```xml
<dependency>
    <groupId>net.simonovski</groupId>
    <artifactId>mail-core</artifactId>
    <version>X.Y.Z</version>
</dependency>

<!-- Only if you send over SMTP. -->
<dependency>
    <groupId>net.simonovski</groupId>
    <artifactId>mail-smtp</artifactId>
    <version>X.Y.Z</version>
</dependency>
```

The API mirrors the Go one, with the Java idioms: `Mail.of(to, locale, templateId, variables)`, `TemplateCatalog` as a
function returning an `Optional<MailTemplate>`, `new TemplateRenderer(catalog)`, and one mailer per transport.

```java
TemplateRenderer renderer = new TemplateRenderer(catalog);

Mailer mailer = new SmtpMailer(
        SmtpConfig.of("smtp.example.com", 587, "noreply@example.com")
                .withCredentials("apikey", System.getenv("SMTP_PASSWORD"))
                .withReplyTo("support@example.com")
                .withStartTlsRequired(true),
        renderer);                         // or BrevoApiMailer(BrevoConfig.of(key, from), renderer),
                                           // ResendApiMailer(ResendConfig.of(key, from), renderer)
mailer.send(Mail.of("customer@example.com", "mk", "subscription-activated", Map.of("name", "Jana")));
```

`send` throws `MailException` (`TemplateNotFoundException`, `TemplateRenderingException`, `MailTransportException`),
unchecked; a construction refusal is an `IllegalArgumentException`.

### Spring Boot

Define a `TemplateCatalog` bean and the autoconfigurations do the rest:
`net.simonovski.mail.spring.MailAutoConfiguration` (mail-core) and
`net.simonovski.mail.smtp.spring.SmtpMailAutoConfiguration` (mail-smtp, ordered before the core one so SMTP wins).
Spring is optional: a plain-Java consumer never needs it. A `Mailer` bean you define yourself wins over both.

The selection is the Go one: SMTP (`MAIL_HOST` and `MAIL_FROM`, `mail-smtp` on the classpath), then **both API keys is a
startup failure naming both**, then Brevo, then Resend, then `LoggingMailer`. With nothing configured, or `MAIL_HOST`
unset, the application still starts: the logging mailer logs the text body at `WARNING` and sends nothing.

Every property binds as `mail.*` in `application.yml` (or any property source but the system environment) and,
exactly, as the environment variable below. Spring's own relaxed binding does not map `MAIL_START_TLS` to
`mail.start-tls`, so the library never lets it read the system environment: these fifteen names alone, by Go's rules,
decide what the real environment sets, and no other relaxed spelling (`MAIL_STARTTLS`) is read. A non-blank variable
wins over the `mail.*` property. A blank value counts as unset; a boolean accepts Go's spellings (`1`, `t`, `true`,
`0`, `f`, `false`, in any of their case forms); `MAIL_TIMEOUT` is a Go duration (`10s`, `1h30m`; `PT10S` and `10d` are
refused) or a bare number of milliseconds; a malformed value fails startup naming the variable.

| Property | Environment variable | Default |
|---|---|---|
| `mail.from` | `MAIL_FROM` | — (required for any real transport) |
| `mail.reply-to` | `MAIL_REPLY_TO` | none |
| `mail.host` | `MAIL_HOST` | none (selects SMTP) |
| `mail.port` | `MAIL_PORT` | `587` |
| `mail.username` | `MAIL_USERNAME` | none |
| `mail.password` | `MAIL_PASSWORD` | none |
| `mail.start-tls` | `MAIL_START_TLS` | `true` |
| `mail.start-tls-required` | `MAIL_START_TLS_REQUIRED` | `false` |
| `mail.timeout` | `MAIL_TIMEOUT` | `10s` |
| `mail.brevo.api-key` | `MAIL_BREVO_API_KEY` | none |
| `mail.brevo.sender-name` | `MAIL_BREVO_SENDER_NAME` | none |
| `mail.brevo.base-url` | `MAIL_BREVO_BASE_URL` | `https://api.brevo.com/v3` |
| `mail.resend.api-key` | `MAIL_RESEND_API_KEY` | none |
| `mail.resend.sender-name` | `MAIL_RESEND_SENDER_NAME` | none |
| `mail.resend.base-url` | `MAIL_RESEND_BASE_URL` | `https://api.resend.com` |

### Where Java and Go differ

Idiom only: Go's `Send` takes a `context.Context` (Java has the thread interrupt), a nil map means none (Java refuses
null), and Go reads the environment through `config.FromEnvironment` where Java reads Spring's `Environment`. Java also
accepts the SMTP mechanisms jakarta.mail offers beyond LOGIN and PLAIN. The SMTP DATA, the Brevo body and the Resend
body are byte-identical to Go's, apart from the Message-ID, the Date and the multipart boundaries. For a private
certificate authority, construct the mailer with an `SSLContext`: `new SmtpMailer(config, renderer, sslContext)`.

## Building

Go:

```
cd golang
gofmt -l .                       # must print nothing
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
scripts/coverage-floor.sh        # go test -race, 90% statement coverage in every package
go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

`-race` needs a C toolchain; on a machine without one, `RACE= scripts/coverage-floor.sh` runs the same gate without it. The
HTTP mailers are tested against `httptest`, the SMTP mailer against an in-process `go-smtp` server (a test-only
dependency), and `testdata/conformance.json` holds the vectors — language tags, escaping, rendering, the exact Brevo
and Resend
request bodies and the SMTP DATA — that the Java version answers identically. No test reaches a live provider.

Java (JDK 25; the wrapper brings Maven):

```
cd java
./mvnw -B verify                 # spotless:check, the tests, and the JaCoCo floors: 90% line, 80% branch per module
```

`./gate.sh` at the repository root runs every gate for both languages (`./gate.sh --quick` only the quick ones). The
behaviour both implement is written down in [`docs/`](docs/).

## License

Licensed under the [Apache License, Version 2.0](LICENSE). Copyright 2026 Blagoj Simonovski; see [NOTICE](NOTICE).
