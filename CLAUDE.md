# mail — repository rules

## What this is

A transactional-mail library in two maintained languages at behavioural parity: Go, the module
`github.com/blagojsk/mail/golang` in `golang/`, and Java, the Maven reactor `net.simonovski:mail` in `java/` (Java 25,
published to Maven Central). The behaviour each one implements is written down in `docs/`. `CLAUDE.md`, `gate.sh`,
`scripts/`, `.github/` and the vectors both suites read (`testdata/conformance.json`) are at the root.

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
  in-process SMTP server) and `github.com/emersion/go-sasl` (which it needs). An addition, for tests alone too, needs a
  written reason: is it genuinely more than a few hundred lines of well-scoped Go?
- **Java**: `mail-core` has no mandatory runtime dependency (Spring is `<optional>`); `mail-smtp` depends on
  `jakarta.mail-api`, with `angus-mail` at runtime scope. Java 25, Spring Boot 4.1.x.

## A thing that looks like a bug and is not

- **`config.NewMailer` treats a variable that is set but empty as unset, and two API keys as an error.** `MAIL_HOST=` is
  exactly what a deployment writes, and "present and empty" must not mean "configured". Brevo and Resend have no
  precedence between them, so configuring both is a refusal, judged on the keys alone.

## Before a commit

```bash
# every gate, in the background; read its exit code
mkdir -p logs && ./gate.sh > logs/check.log 2>&1
```

- **`./gate.sh --quick`** is the part without the long tests: formatting, vet, staticcheck, shellcheck and actionlint,
  the tests of the release and gate scripts, and lines of at most 120 characters in what a branch adds.
- **The heavy part** is the Go tests with the race detector, `mvn verify` over the whole reactor and govulncheck. It
  waits for the machine's one lock (`scripts/gate-lock.sh`). Never two gates or Maven builds in one tree; read their own
  exit code. `scripts/gate-run.sh <repo> <branch>` runs a pushed branch's gate in a fresh worktree and keeps its log in
  `$HOME/.local/state/gate/gate-logs`.
- It needs JDK 25, found through `/usr/libexec/java_home`, a C toolchain, for the race detector, and shellcheck and
  actionlint. Maven run by hand needs `JAVA_HOME` at JDK 25 and builds the whole reactor: never `-pl` without `-am`.
- **Floors, which only go up**: Go 90% of statements per package, except `internal/mailtest`
  (`golang/scripts/coverage-floor.sh`); Java 90% of lines and 80% of branches per module. A changed gate or floor is
  first seen failing on a deliberate violation.
- staticcheck and govulncheck run at pinned versions through `go run`, never from `go.mod`.
- A test asserts the wire, never a round trip.
- Secrets are compared in constant time (`hmac.Equal`, `crypto/subtle`, `MessageDigest.isEqual`), never with `==`.
- Java here is plain: records, `final` parameters, no Lombok. Spring is `<optional>`, and an autoconfiguration switches
  on a bound property being non-blank, never on `@ConditionalOnProperty`, which counts a present but empty property as
  set.
- No signature in either language takes a consumer's domain type: no `User`, `Order` or `Listing`. A change that would
  be easier with one is the wrong change.
- Without a C toolchain, `(cd golang && RACE= scripts/coverage-floor.sh)` runs the tests, but that run does not stand in
  for `./gate.sh`.

## From a branch to master

- Branch from master, with a pull request. Merge master in; never rebase or force-push. Conventional commits. No commit,
  pull request or file credits a tool. New behaviour comes with a test that fails without it. A slow or flaky test is
  fixed at its cause, never skipped or given a longer timeout. A comment gives only a reason that is not obvious, an
  invariant or a workaround.
- **Every pull request is reviewed by someone other than its author**, each finding is checked against the code before
  it is fixed or rejected, and the fixes are confirmed.
- **It merges only on the maintainer's explicit approval, for that branch at that commit**, once the gate passed there
  with current master in it and the review's findings are addressed, as a merge commit. A check that could not run has
  failed: name it when you ask.
- **GitHub runs only its security checks** (code and secret scanning, `dependency-review.yml`) and the release. They
  must have passed at that commit too, or the maintainer names and accepts what they found: read them before you ask,
  and name any that failed or still runs. Dependency review sees only a version that a `pom.xml` or `go.mod` states for
  the package itself: not what a package brings along, not what an imported BOM sets, not an action (ours are pinned by
  commit), and no tool of `gate.sh`.
- GitHub opens a pull request by itself for a package with a known vulnerability. Its commit is a `build`, which
  releases nothing, so the raise ships with the next release. Where users cannot wait, raise it on a branch of our own
  as `fix(java)` or `fix(golang)` and close GitHub's. Every other dependency is raised by hand.
- Never commit or print a secret, an `.env` file, a database dump, personal data or a real certificate.

## Releases

Each language is versioned on its own from the conventional commits that touch its directory
(`scripts/next-version.sh --prefix v --path java`, `--prefix golang/v --path golang`). A push to master tags and
releases a language once it has a first tag; the first tag of each is pushed by hand, so the repository is pushed
without tags. The three Java artifacts (`mail`, `mail-core`, `mail-smtp`) publish together at one version. Maven Central
refuses to overwrite a version, so the workflow first checks which of the three have it: none, deploy; all, skip the
deploy and only cut the GitHub release (the safe re-run); some, fail by name as partially published. A broken or partial
release needs the next version: a releasable commit under `java/`, or a `Release-As: vX.Y.Z` footer on a commit under
`java/` (`golang/vX.Y.Z` under `golang/`; elsewhere it is ignored). Every action is pinned to a full commit SHA, never a
moving tag. The release build runs no tests, since the gate ran before the merge, and only it uses the Maven profile
`release`, which signs and publishes. A failed release is run again, never tagged again. A merge whose queued run a
later merge replaced ships in that later version; a run that a tag's run replaced, or a hand-pushed tag whose queued run
was replaced, is run again, since `release-tag.sh` builds a tag that has no release yet. Below 1.0.0 a breaking change
raises the minor, and a `!` on a ci, docs, chore, test, style or build commit raises nothing.
