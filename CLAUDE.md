# mail — repository rules

## What this is

A transactional-mail library in two maintained languages at behavioural parity: Go, the module
`github.com/blagojsk/mail/golang` in `golang/`, and Java, the Maven reactor `net.simonovski:mail` in `java/` (Java 25,
published to Maven Central). The behaviour each one implements is written down in `docs/`. `CLAUDE.md`, `gate.sh`,
`scripts/`, `.github/`, `.claude/` and the vectors both suites read (`testdata/conformance.json`) are at the root.

## Never, unless explicitly asked

- **Push a tag, or publish.** A merge into master is released by `release.yml` (Java `vX.Y.Z` to Maven Central, Go
  `golang/vX.Y.Z`). A version tag pushed by hand is a release too, and a Maven Central version can never be replaced.
- Add a runtime dependency to the Go module, or a mandatory one to `mail-core`.
- Set a secret. The release workflow names the ones it reads; the maintainer sets them.

## Architecture

Two implementations of one contract, both maintained at behavioural parity.

**Go**: one module, `github.com/blagojsk/mail/golang`, in `golang/`.

```
mail           the contract (Mail, Sender, Attachment, MailTemplate, TemplateCatalog, TemplateRenderer, RenderedMail,
               RecordedMail, Mailer, the errors), and the implementations that need nothing: LoggingMailer (log/slog)
               and RecordingMailer
mail/brevo     Config, Mailer: Brevo's /smtp/email over net/http
mail/resend    Config, Mailer: Resend's /emails over net/http
mail/smtp      Config, Mailer over net/smtp, and FromProperties
mail/config    Properties (the MAIL_* environment), NewMailer (the selection precedence)
mail/internal  check (the shared refusals), htmlesc, jsonw, httpapi, mailtest (test support)
```

**Java**: a Maven reactor in `java/`, parent `net.simonovski:mail`.

```
mail-core      net.simonovski:mail-core: the contract, TemplateRenderer, LoggingMailer, RecordingMailer, the Brevo and
               Resend mailers, and the optional Spring autoconfiguration (MailAutoConfiguration, MailProperties). No
               mandatory runtime dependency.
mail-smtp      net.simonovski:mail-smtp: SmtpMailer over jakarta.mail as the transport only, WireMessage (the port of
               the Go message writer, so the DATA bytes are Go's), SmtpMailAutoConfiguration
```

`testdata/conformance.json` holds the vectors both languages answer identically: language tags, escaping, rendering,
the Brevo and Resend bodies and the SMTP DATA lines (only the Message-ID, the Date and the multipart boundaries are
normalised before comparing). Go reads it through `mailtest.LoadConformance`, Java as a test resource.

The split is about the dependency, not about tidiness: `mail` and `mail/config` never import `mail/smtp`, and
`mail-core` never depends on `mail-smtp`, so a consumer who only ever calls Brevo does not link an SMTP client.
`config.NewMailer` takes the SMTP factory as an option for that reason.

## Two languages, one behaviour

- **A behaviour change lands in both languages on the same branch**, proven by a vector in `testdata/conformance.json`
  that both suites read. A change to what either mailer writes changes the vectors and both implementations in one
  commit. A vector's expected value comes from the provider's documentation or the RFC, not from running the code.
- **A new rule or invariant is written into its page in `docs/` in the same commit as the code.**
- Providers are faked: WireMock or an in-process SMTP server on the Java side, `httptest` and `go-smtp` on the Go side.
  No test reaches a live provider.

## Conventions

- **Constructors return `(T, error)`** and refuse eagerly with `errors.Is(err, mail.ErrInvalid)`; what `Send` returns
  matches `mail.ErrMail`. Immutable values: unexported fields, accessors, `WithX` returning a copy.
- **`Send` takes a `context.Context`.** A cancelled one is a `*mail.TransportError`.
- A doc comment on every exported identifier.

## Dependencies

- **Go**: zero third-party runtime dependencies. The standard library is `net/smtp`, `net/http`, `mime`, `crypto/tls`,
  `log/slog`. `go.mod` requires two MIT-licensed modules that only the tests import: `github.com/emersion/go-smtp` (the
  in-process SMTP server) and `github.com/emersion/go-sasl` (which it needs).
- **Java**: `mail-core` has no mandatory runtime dependency (Spring is `<optional>`); `mail-smtp` depends on
  `jakarta.mail-api`, with `angus-mail` at runtime scope. Java 25, Spring Boot 4.1.x.

## A thing that looks like a bug and is not

- **`config.NewMailer` treats a variable that is set but empty as unset, and two API keys as an error.** `MAIL_HOST=` is
  exactly what a deployment writes, and "present and empty" must not mean "configured". Brevo and Resend have no
  precedence between them, so configuring both is a refusal, judged on the keys alone.

## Releases

Each language is versioned on its own from the conventional commits that touch its directory (`scripts/next-version.sh
--prefix v --path java`, `--prefix golang/v --path golang`). A push to master tags and releases a language once it has a
first tag; the first tag of each is pushed by hand, so the repository is pushed without tags. The three Java artifacts
(`mail`, `mail-core`, `mail-smtp`) publish together at one version. Maven Central refuses to overwrite a version, so the
workflow first checks which of the three have it: none, deploy; all, skip the deploy and only cut the GitHub release
(the safe re-run); some, fail by name as partially published. A broken or partial release needs the next version: a
releasable commit under `java/`, or a `Release-As: vX.Y.Z` footer on a commit under `java/` (`golang/vX.Y.Z` under
`golang/`; elsewhere it is ignored). Actions are pinned to a SHA and replaced queued runs are re-run as
`.claude/rules/gates.md` says.

## Build

```bash
# every gate, in the background; read its exit code
mkdir -p logs && ./gate.sh > logs/check.log 2>&1
```

Without a C toolchain, `(cd golang && RACE= scripts/coverage-floor.sh)` runs the tests, but that run does not
stand in for `./gate.sh`.
